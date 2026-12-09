package jobapi_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	companyv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1/companyv1connect"
	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// The fixtures have the shape of live responses. The company is invented.
const leverBoard = `[
{"additionalPlain":"Perks.","additional":"<div>Perks.</div>",
 "categories":{"commitment":"Full-time","department":"Engineering","location":"Dublin","team":"Platform","allLocations":["Dublin","Cork, Munster"]},
 "createdAt":1767225600000,"descriptionPlain":"Build things.","description":"<div>Build &amp; run &lt;things&gt;.</div>",
 "lists":[{"text":"You have","content":"<li>Go</li><li>SQL</li>"}],
 "id":"11111111-aaaa-bbbb-cccc-000000000001","text":"Go Engineer","country":"IE","workplaceType":"hybrid",
 "hostedUrl":"https://jobs.lever.co/acme/11111111-aaaa-bbbb-cccc-000000000001",
 "applyUrl":"https://jobs.lever.co/acme/11111111-aaaa-bbbb-cccc-000000000001/apply",
 "salaryRange":{"min":80000,"max":100000,"currency":"EUR","interval":"per-year-salary"}},
{"categories":{"location":"Remote"},"createdAt":1767139200000,"description":"<p>On call.</p>","lists":[],
 "id":"11111111-aaaa-bbbb-cccc-000000000002","text":"SRE","workplaceType":"unspecified",
 "hostedUrl":"https://jobs.lever.co/acme/11111111-aaaa-bbbb-cccc-000000000002"}
]`

const ashbyBoard = `{"apiVersion":"1","jobs":[
{"id":"22222222-aaaa-bbbb-cccc-000000000001","title":"Go Engineer","department":"Engineering","team":"Platform",
 "employmentType":"FullTime","location":"Dublin","isListed":true,"isRemote":false,"workplaceType":"Hybrid",
 "publishedAt":"2026-01-01T00:00:00.532+00:00",
 "address":{"postalAddress":{"addressLocality":"Dublin","addressRegion":"Leinster","addressCountry":"Ireland"}},
 "secondaryLocations":[{"location":"Cork","address":{"postalAddress":{"addressCountry":"Ireland"}}}],
 "jobUrl":"https://jobs.ashbyhq.com/Acme/22222222-aaaa-bbbb-cccc-000000000001",
 "descriptionHtml":"<p>Build &amp; run &lt;things&gt;.</p><ul><li>Go</li></ul>","descriptionPlain":"Build",
 "compensation":{"summaryComponents":[
   {"compensationType":"EquityPercentage","interval":"NONE","currencyCode":null,"minValue":null,"maxValue":null},
   {"compensationType":"Salary","interval":"1 YEAR","currencyCode":"EUR","minValue":80000,"maxValue":100000}]}},
{"id":"22222222-aaaa-bbbb-cccc-000000000002","title":"SRE","location":"Remote","isListed":true,
 "workplaceType":null,"publishedAt":"2025-12-31T00:00:00.000+00:00","descriptionHtml":"<p>On call.</p>",
 "jobUrl":"https://jobs.ashbyhq.com/Acme/22222222-aaaa-bbbb-cccc-000000000002","compensation":{"summaryComponents":[]}},
{"id":"22222222-aaaa-bbbb-cccc-000000000003","title":"Hidden","isListed":false,
 "jobUrl":"https://jobs.ashbyhq.com/Acme/22222222-aaaa-bbbb-cccc-000000000003"}
]}`

type fixtureBoard struct {
	mu     sync.Mutex
	status int
	body   string
	paths  []string
}

func (b *fixtureBoard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.paths = append(b.paths, r.URL.RequestURI())
	w.WriteHeader(b.status)
	_, _ = w.Write([]byte(b.body))
}

func (b *fixtureBoard) serve(status int, body string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.status, b.body = status, body
}

func TestLeverAndAshbyBoards(t *testing.T) {
	tests := []struct {
		name, url, board, path, slug, employment, description string
		kind                                                  companyv1.AtsKind
		locations                                             []string
		first                                                 store.Location
		bad                                                   []string
	}{
		{
			name: "lever", url: "https://jobs.lever.co/acme", board: leverBoard,
			path: "/global/v0/postings/acme?mode=json", slug: "acme", kind: companyv1.AtsKind_ATS_KIND_LEVER,
			employment: "full_time", description: "Build & run <things>.\nYou have\nGo\nSQL\nPerks.",
			locations: []string{"Dublin", "Cork, Munster"}, first: store.Location{Raw: "Dublin", Country: "IE"},
			bad: []string{``, `{}`, `{"ok":false}`, `null`, `[{"text":"x"}]`, `[null]`, `[{"id":"1"},`},
		},
		{
			name: "lever eu", url: "https://jobs.eu.lever.co/acme", board: leverBoard,
			path: "/eu/v0/postings/acme?mode=json", slug: "eu:acme", kind: companyv1.AtsKind_ATS_KIND_LEVER,
			employment: "full_time", description: "Build & run <things>.\nYou have\nGo\nSQL\nPerks.",
			locations: []string{"Dublin", "Cork, Munster"}, first: store.Location{Raw: "Dublin", Country: "IE"},
			bad: []string{`{}`},
		},
		{
			name: "ashby", url: "https://jobs.ashbyhq.com/Acme", board: ashbyBoard,
			path: "/ashby/posting-api/job-board/acme?includeCompensation=true", slug: "acme",
			kind: companyv1.AtsKind_ATS_KIND_ASHBY, employment: "full_time",
			description: "Build & run <things>.\nGo", locations: []string{"Dublin", "Cork"},
			first: store.Location{Raw: "Dublin", City: "Dublin", Region: "Leinster", Country: "Ireland"},
			bad:   []string{``, `{}`, `{"jobs":null}`, `[]`, `{"jobs":[{"title":"x"}]}`, `{"jobs":[null]}`, `{"jobs":[`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			board := &fixtureBoard{status: http.StatusOK, body: tt.board}
			boardServer := httptest.NewServer(board)
			t.Cleanup(boardServer.Close)

			db := openStore(t)
			client := &ats.Client{
				LeverURL: boardServer.URL + "/global", LeverEUURL: boardServer.URL + "/eu", AshbyURL: boardServer.URL + "/ashby",
			}
			mux := http.NewServeMux()
			mux.Handle(companyapi.Handler(db, client))
			server := httptest.NewServer(mux)
			t.Cleanup(server.Close)
			added, err := companyv1connect.NewCompanyServiceClient(server.Client(), server.URL).AddCompany(ctx,
				connect.NewRequest(&companyv1.AddCompanyRequest{Url: tt.url, Name: "Acme"}))
			if err != nil {
				t.Fatalf("AddCompany: %v", err)
			}
			if c := added.Msg.GetCompany(); c.GetAtsKind() != tt.kind || c.GetSlug() != tt.slug || added.Msg.GetPostingsFound() != 2 {
				t.Fatalf("added = %v", added.Msg)
			}

			now := time.Now()
			clock := func() time.Time { return now }
			poller := poll.NewPoller(db, client)
			poller.Now = clock
			runner := queue.New(db, queue.Config{Now: clock})
			// A detail item would stay queued, which the claim at the end finds.
			runner.Handle("poll", poller.HandlePoll, poller.HostOf)
			runner.Handle("normalize", (&normalize.Normalizer{Store: db}).Handle, nil)
			drain := func() {
				t.Helper()
				for range 50 {
					ran, err := runner.RunOnce(ctx)
					if err != nil {
						t.Fatalf("RunOnce: %v", err)
					}
					if !ran {
						return
					}
				}
				t.Fatal("runner did not go idle")
			}
			repoll := func() {
				t.Helper()
				now = now.Add(2 * time.Hour)
				if _, err := queue.EnqueuePoll(ctx, db, added.Msg.GetCompany().GetId(), now, now); err != nil {
					t.Fatal(err)
				}
				drain()
			}
			drain()

			check := func() []*jobv1.Job {
				t.Helper()
				jobs := list(t, newClient(t, db), 0, "").GetJobs()
				if got, want := titles(jobs), []string{"Go Engineer", "SRE"}; !slices.Equal(got, want) {
					t.Fatalf("titles = %q, want %q", got, want)
				}
				return jobs
			}
			jobs := check()
			full, bare := jobs[0], jobs[1]
			if full.GetDepartment() != "Engineering" || !slices.Equal(full.GetLocations(), tt.locations) ||
				full.GetSalaryMin() != 80000 || full.GetSalaryMax() != 100000 || full.GetSalaryCurrency() != "EUR" ||
				full.GetEmploymentType() != tt.employment || !strings.HasPrefix(full.GetUrl(), "https://jobs.") ||
				full.GetAgeBasisTime().AsTime().Truncate(time.Second) != time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) {
				t.Errorf("job = %v", full)
			}
			if bare.SalaryMin != nil || bare.SalaryMax != nil || bare.GetEmploymentType() != "unknown" {
				t.Errorf("bare job = %v", bare)
			}
			n, err := db.GetNormalized(ctx, full.GetId())
			if err != nil || n.Description != tt.description || n.Team != "Platform" || len(n.Locations) != 2 || n.Locations[0] != tt.first {
				t.Errorf("normalized = %+v, %v", n, err)
			}

			before, err := db.LatestSnapshot(ctx, full.GetId())
			if err != nil {
				t.Fatal(err)
			}
			repoll()
			check()
			if after, _ := db.LatestSnapshot(ctx, full.GetId()); after.ID != before.ID {
				t.Error("an identical poll added a Snapshot")
			}

			for _, bad := range tt.bad {
				board.serve(http.StatusOK, bad)
				repoll()
				check()
				if info, _ := db.PollInfo(ctx, added.Msg.GetCompany().GetId()); !strings.Contains(info.LastError, "incomplete") {
					t.Errorf("body %q: last error = %q", bad, info.LastError)
				}
			}
			for _, status := range []int{http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError} {
				board.serve(status, tt.board)
				repoll()
				check()
			}

			for _, p := range board.paths {
				if p != tt.path {
					t.Fatalf("request = %q, want only %q", p, tt.path)
				}
			}
			if _, err := db.ClaimWorkItem(ctx, []string{"detail"}, now.Add(1000*time.Hour), time.Minute); err == nil {
				t.Error("a detail item was queued")
			}
		})
	}
}
