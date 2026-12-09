package jobapi_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"connectrpc.com/connect"

	companyv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1/companyv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/companyapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// A Company added over the API is polled without a scheduler tick, and its Jobs
// are listed.
func TestAddCompanyThenListJobs(t *testing.T) {
	boardServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/boards/acme/jobs":
			_, _ = fmt.Fprint(w, `{"jobs":[
				{"id":1,"absolute_url":"https://x/1","updated_at":"2026-01-02T00:00:00Z","title":"Go Engineer","location":{"name":"Dublin"}},
				{"id":2,"absolute_url":"https://x/2","updated_at":"2026-01-02T00:00:00Z","title":"SRE"}],"meta":{"total":2}}`)
		case "/v1/boards/acme/jobs/1":
			_, _ = fmt.Fprint(w, `{"first_published":"2026-01-02T00:00:00Z"}`)
		case "/v1/boards/acme/jobs/2":
			_, _ = fmt.Fprint(w, `{"first_published":"2026-01-01T00:00:00Z"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(boardServer.Close)

	db := openStore(t)
	atsClient := &ats.Client{BaseURL: boardServer.URL}
	mux := http.NewServeMux()
	mux.Handle(companyapi.Handler(db, atsClient))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	companies := companyv1connect.NewCompanyServiceClient(server.Client(), server.URL)
	_, err := companies.AddCompany(t.Context(), connect.NewRequest(&companyv1.AddCompanyRequest{
		Url: "https://boards.greenhouse.io/acme", Name: "Acme",
	}))
	if err != nil {
		t.Fatalf("AddCompany: %v", err)
	}

	poller := poll.NewPoller(db, atsClient)
	runner := queue.New(db, queue.Config{})
	runner.Handle("poll", poller.HandlePoll, poller.HostOf)
	runner.Handle("detail", poller.HandleDetail, poller.HostOf)
	normalizer := &normalize.Normalizer{Store: db}
	runner.Handle("normalize", normalizer.Handle, func(store.WorkItem) string { return "" })
	for i := 0; ; i++ {
		ran, err := runner.RunOnce(t.Context())
		if err != nil {
			t.Fatalf("RunOnce: %v", err)
		}
		if !ran {
			break
		}
		if i > 50 {
			t.Fatal("runner did not go idle")
		}
	}

	jobs := list(t, newClient(t, db), 0, "").GetJobs()
	if got, want := titles(jobs), []string{"Go Engineer", "SRE"}; !slices.Equal(got, want) {
		t.Fatalf("titles = %q, want %q", got, want)
	}
	if jobs[0].GetCompanyName() != "Acme" || !slices.Equal(jobs[0].GetLocations(), []string{"Dublin"}) {
		t.Errorf("job = %v", jobs[0])
	}
}
