package jobapi_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	companyv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1/companyv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
)

const (
	personioEngineer = `<position><id>1</id><office>Berlin</office><department>Technology</department><name>Go Engineer</name>` +
		`<jobDescriptions><jobDescription><name>Role</name><value><![CDATA[<p>Hybrid work.</p>]]></value></jobDescription></jobDescriptions>` +
		`<employmentType>permanent</employmentType><schedule>full-time</schedule></position>`
	personioSRE = `<position><id>2</id><name>SRE</name><jobDescriptions><jobDescription><name>Role</name>` +
		`<value>Run it.</value></jobDescription></jobDescriptions></position>`
)

func TestPersonioBoard(t *testing.T) {
	ctx := t.Context()
	feed := func(positions string) string { return "<workzag-jobs>" + positions + "</workzag-jobs>" }
	board := &fixtureBoard{status: http.StatusOK, body: feed(personioEngineer + personioSRE)}
	boardServer := httptest.NewServer(board)
	t.Cleanup(boardServer.Close)

	db := openStore(t)
	client := &ats.Client{PersonioURL: boardServer.URL + "/{slug}"}
	mux := http.NewServeMux()
	mux.Handle(companyapi.Handler(db, client))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	added, err := companyv1connect.NewCompanyServiceClient(server.Client(), server.URL).AddCompany(ctx,
		connect.NewRequest(&companyv1.AddCompanyRequest{Url: "https://acme.jobs.personio.de", Name: "Acme"}))
	if err != nil {
		t.Fatalf("AddCompany: %v", err)
	}

	now := time.Now()
	clock := func() time.Time { return now }
	poller := poll.NewPoller(db, client)
	poller.Now = clock
	runner := queue.New(db, queue.Config{Now: clock})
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

	jobs := list(t, newClient(t, db), 0, "").GetJobs()
	if got := slices.Sorted(slices.Values(titles(jobs))); !slices.Equal(got, []string{"Go Engineer", "SRE"}) {
		t.Fatalf("titles = %q", got)
	}
	if jobs[0].GetTitle() != "Go Engineer" {
		slices.Reverse(jobs)
	}
	engineer := jobs[0]
	if engineer.GetDepartment() != "Technology" || !slices.Equal(engineer.GetLocations(), []string{"Berlin"}) ||
		engineer.GetEmploymentType() != "full_time" || engineer.GetUrl() != "https://acme.jobs.personio.de/job/1" {
		t.Errorf("job = %v", engineer)
	}
	before, err := db.LatestSnapshot(ctx, engineer.GetId())
	if err != nil {
		t.Fatal(err)
	}

	// The other posting leaves the board, so its Job closes.
	board.serve(http.StatusOK, feed(personioEngineer))
	repoll()
	if after, _ := db.LatestSnapshot(ctx, engineer.GetId()); after.ID != before.ID {
		t.Error("an unchanged posting added a Snapshot")
	}
	open := map[string]bool{}
	for _, j := range jobs {
		job, err := db.GetJob(ctx, j.GetId())
		if err != nil {
			t.Fatal(err)
		}
		open[job.ExternalID] = job.ClosedAt == nil
	}
	if !open["1"] || open["2"] {
		t.Errorf("open = %v", open)
	}
}
