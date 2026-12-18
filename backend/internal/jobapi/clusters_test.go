package jobapi_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1/jobv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/cluster"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
)

func TestListClusters(t *testing.T) {
	db := openStore(t)
	clusters := &cluster.Service{
		Store: db, Model: model, Result: jobapi.DefaultResult(db, model),
		MinSimilarity: 0.9, MinSize: 2,
	}
	mux := http.NewServeMux()
	mux.Handle(jobapi.Handler(db, jobapi.WithEmbeddings(model), jobapi.WithClusters(clusters)))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := jobv1connect.NewJobServiceClient(server.Client(), server.URL)
	ask := func(size int32, token string) *jobv1.ListClustersResponse {
		t.Helper()
		res, err := client.ListClusters(t.Context(),
			connect.NewRequest(&jobv1.ListClustersRequest{PageSize: size, PageToken: token}))
		if err != nil {
			t.Fatalf("ListClusters: %v", err)
		}
		return res.Msg
	}

	// Seven Jobs that are alike, and two that are alike.
	acme := addCompany(t, db, "acme")
	var large []int64
	for i := range 7 {
		id := addJob(t, db, acme, "engineer "+strconv.Itoa(i), 1, i+1)
		addVector(t, db, id, 1, 0)
		large = append(large, id)
	}
	var small []int64
	for i := range 2 {
		id := addJob(t, db, acme, "designer "+strconv.Itoa(i), 1, 1)
		addVector(t, db, id, 0, 1)
		small = append(small, id)
	}

	if got := ask(0, ""); !got.GetPending() || len(got.GetClusters()) != 0 {
		t.Errorf("before the computation = %v", got)
	}
	if err := clusters.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	// The best Job of the large cluster is ignored after the computation.
	if err := db.SetJobIgnored(t.Context(), large[6], true); err != nil {
		t.Fatal(err)
	}
	// The count includes a Job that the cluster does not show.
	for _, id := range []int64{large[0], large[5]} {
		if err := db.SetJobApplied(t.Context(), id, true, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	got := ask(1, "")
	if got.GetPending() || got.GetTotalClusterCount() != 2 || got.GetJobCount() != 9 ||
		got.GetComparedCount() != 9 || got.GetClusteredCount() != 9 || len(got.GetClusters()) != 1 {
		t.Fatalf("first page = %v", got)
	}
	first := got.GetClusters()[0]
	want := []string{"engineer 5", "engineer 4", "engineer 3", "engineer 2", "engineer 1"}
	if first.GetSize() != 7 || first.GetAppliedCount() != 2 || !slices.Equal(titles(first.GetJobs()), want) ||
		!slices.Contains(first.GetTerms(), "engineer") {
		t.Errorf("first cluster = %v", first)
	}
	next := ask(1, got.GetNextPageToken())
	if len(next.GetClusters()) != 1 || next.GetClusters()[0].GetSize() != 2 || next.GetNextPageToken() != "" {
		t.Errorf("second page = %v", next)
	}

	// The cluster with the most applied Jobs comes first, also across pages.
	for _, id := range []int64{large[0], large[5]} {
		if err := db.SetJobApplied(t.Context(), id, false, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetJobApplied(t.Context(), small[0], true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if top := ask(1, "").GetClusters()[0]; top.GetSize() != 2 || top.GetAppliedCount() != 1 {
		t.Errorf("top cluster = %v", top)
	}

	saveSet(t, db, "mine", weight(1, "designer"))
	if !ask(0, "").GetOutdated() {
		t.Error("not outdated after a Rule Set change")
	}
}
