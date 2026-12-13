package jobapi_test

import (
	"context"
	"fmt"
	"net"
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

const (
	careersOrigin    = "https://careers.example.com"
	careersEngineer  = "/job/R1/data-engineer"
	careersScientist = "/job/R2/data-scientist"
)

// fakeCareers is a careers site with two job pages. The sitemap names the pages
// in listed, and sitemapStatus refuses it.
type fakeCareers struct {
	mu            sync.Mutex
	listed        []string
	sitemapStatus int
}

func (f *fakeCareers) serve(sitemapStatus int, listed ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sitemapStatus, f.listed = sitemapStatus, listed
}

func (f *fakeCareers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	page := func(title, city, description string) {
		_, _ = fmt.Fprintf(w, `<script type="application/ld+json">{"@type":"JobPosting","title":%q,"description":%q,`+
			`"datePosted":"2026-01-02","jobLocation":{"@type":"Place","address":{"addressLocality":%q,"addressCountry":"US"}}}</script>`,
			title, description, city)
	}
	switch r.URL.Path {
	case "/sitemap.xml":
		if f.sitemapStatus != http.StatusOK {
			w.WriteHeader(f.sitemapStatus)
			return
		}
		_, _ = fmt.Fprint(w, `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
		for _, path := range f.listed {
			_, _ = fmt.Fprintf(w, "<url><loc>%s%s</loc></url>", careersOrigin, path)
		}
		_, _ = fmt.Fprint(w, "</urlset>")
	case careersEngineer:
		page("Senior Data Engineer", "Austin", "<p>Build pipelines.</p>")
	case careersScientist:
		page("Senior Data Scientist", "Boston", "<p>Train models.</p>")
	default:
		http.NotFound(w, r)
	}
}

// careersBoard adds the fake site as a Company and works its queue until idle.
// repoll does the next Poll two hours later.
func careersBoard(t *testing.T) (site *fakeCareers, db *store.Store, companyID int64, repoll func()) {
	t.Helper()
	ctx := t.Context()
	site = &fakeCareers{sitemapStatus: http.StatusOK, listed: []string{careersEngineer, careersScientist}}
	siteServer := httptest.NewTLSServer(site)
	t.Cleanup(siteServer.Close)
	transport := siteServer.Client().Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // The test certificate has other names.
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, siteServer.Listener.Addr().String())
	}

	db = openStore(t)
	client := &ats.Client{CareerSiteTransport: transport}
	mux := http.NewServeMux()
	mux.Handle(companyapi.Handler(db, client))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	added, err := companyv1connect.NewCompanyServiceClient(server.Client(), server.URL).AddCompany(ctx,
		connect.NewRequest(&companyv1.AddCompanyRequest{Url: careersOrigin + "/sitemap.xml", Name: "Acme"}))
	if err != nil {
		t.Fatalf("AddCompany: %v", err)
	}
	companyID = added.Msg.GetCompany().GetId()

	now := time.Now()
	clock := func() time.Time { return now }
	poller := poll.NewPoller(db, client)
	poller.Now = clock
	runner := queue.New(db, queue.Config{Now: clock})
	runner.Handle("poll", poller.HandlePoll, poller.HostOf)
	runner.Handle("detail", poller.HandleDetail, poller.HostOf)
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
	repoll = func() {
		t.Helper()
		now = now.Add(2 * time.Hour)
		if _, err := queue.EnqueuePoll(ctx, db, companyID, now, now); err != nil {
			t.Fatal(err)
		}
		drain()
	}
	drain()
	return site, db, companyID, repoll
}

// careersJobs gives the listed Jobs in the order of their titles.
func careersJobs(t *testing.T, db *store.Store) []*jobv1.Job {
	t.Helper()
	jobs := list(t, newClient(t, db), 0, "").GetJobs()
	slices.SortFunc(jobs, func(a, b *jobv1.Job) int { return strings.Compare(a.GetTitle(), b.GetTitle()) })
	return jobs
}

func TestCareersEndToEnd(t *testing.T) {
	_, db, _, _ := careersBoard(t)

	jobs := careersJobs(t, db)
	if got, want := titles(jobs), []string{"Senior Data Engineer", "Senior Data Scientist"}; !slices.Equal(got, want) {
		t.Fatalf("titles = %q, want %q", got, want)
	}
	engineer := jobs[0]
	if engineer.GetCompanyName() != "Acme" || engineer.GetUrl() != careersOrigin+careersEngineer ||
		len(engineer.GetLocations()) != 1 || !strings.Contains(engineer.GetLocations()[0], "Austin") {
		t.Errorf("job = %v", engineer)
	}
	got, err := newClient(t, db).GetJob(t.Context(), connect.NewRequest(&jobv1.GetJobRequest{Id: engineer.GetId()}))
	if err != nil || got.Msg.GetDescription() != "Build pipelines." {
		t.Errorf("description = %q, %v", got.Msg.GetDescription(), err)
	}
}

func TestCareersJobClosesWhenGone(t *testing.T) {
	site, db, _, repoll := careersBoard(t)
	jobs := careersJobs(t, db)
	if len(jobs) != 2 {
		t.Fatalf("titles = %q", titles(jobs))
	}

	site.serve(http.StatusOK, careersEngineer)
	repoll()

	for i, wantClosed := range []bool{false, true} {
		job, err := db.GetJob(t.Context(), jobs[i].GetId())
		if err != nil {
			t.Fatal(err)
		}
		if closed := job.ClosedAt != nil; closed != wantClosed {
			t.Errorf("%s: closed = %v, want %v", jobs[i].GetTitle(), closed, wantClosed)
		}
	}
}

func TestCareersBlockedPollClosesNothing(t *testing.T) {
	site, db, companyID, repoll := careersBoard(t)
	jobs := careersJobs(t, db)
	if len(jobs) != 2 {
		t.Fatalf("titles = %q", titles(jobs))
	}

	site.serve(http.StatusForbidden)
	repoll()

	info, err := db.PollInfo(t.Context(), companyID)
	if err != nil || info.LastError != ats.ErrBlocked.Error() || info.OpenJobs != 2 {
		t.Errorf("poll info = %+v, %v", info, err)
	}
	for _, j := range jobs {
		job, err := db.GetJob(t.Context(), j.GetId())
		if err != nil || job.ClosedAt != nil {
			t.Errorf("%s: %+v, %v", j.GetTitle(), job, err)
		}
	}
}
