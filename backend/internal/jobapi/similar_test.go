package jobapi_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1/jobv1connect"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/jobapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const model = "fake"

func embeddingClient(t *testing.T, db *store.Store) jobv1connect.JobServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(jobapi.Handler(db, jobapi.WithEmbeddings(model)))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return jobv1connect.NewJobServiceClient(server.Client(), server.URL)
}

func addVector(t *testing.T, db *store.Store, id int64, v ...float32) {
	t.Helper()
	in, err := db.EmbedInput(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveEmbedding(t.Context(), id, model, "h", in, v); err != nil {
		t.Fatal(err)
	}
}

func star(t *testing.T, c jobv1connect.JobServiceClient, id int64, starred bool) {
	t.Helper()
	if _, err := c.SetJobStarred(t.Context(), connect.NewRequest(&jobv1.SetJobStarredRequest{Id: id, Starred: starred})); err != nil {
		t.Fatalf("SetJobStarred: %v", err)
	}
}

func similarity(least float64) *rulesv1.Rule {
	return &rulesv1.Rule{Kind: rulesv1.RuleKind_RULE_KIND_REQUIRE, Criterion: &rulesv1.Rule_SimilarToStarred{
		SimilarToStarred: &rulesv1.SimilarityCriterion{MinSimilarity: least},
	}}
}

func TestListSimilarJobs(t *testing.T) {
	db := openStore(t)
	client := embeddingClient(t, db)
	acme := addCompany(t, db, "acme")
	from := addJob(t, db, acme, "from", 1, 0)
	near := addJob(t, db, acme, "near", 1, 0)
	far := addJob(t, db, acme, "far", 1, 0)
	ignored := addJob(t, db, acme, "ignored", 1, 0)
	bare := addJob(t, db, acme, "bare", 1, 0)
	addVector(t, db, from, 1, 0)
	addVector(t, db, near, 0.8, 0.6)
	addVector(t, db, far, 0, 1)
	addVector(t, db, ignored, 1, 0)
	if err := db.SetJobIgnored(t.Context(), ignored, true); err != nil {
		t.Fatal(err)
	}

	res, err := client.ListSimilarJobs(t.Context(), connect.NewRequest(&jobv1.ListSimilarJobsRequest{Id: from}))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, j := range res.Msg.GetJobs() {
		got = append(got, j.GetJob().GetTitle())
	}
	if !slices.Equal(got, []string{"near", "far"}) || res.Msg.GetPending() {
		t.Errorf("similar = %v pending %v", got, res.Msg.GetPending())
	}

	res, err = client.ListSimilarJobs(t.Context(), connect.NewRequest(&jobv1.ListSimilarJobsRequest{Id: bare}))
	if err != nil || !res.Msg.GetPending() || len(res.Msg.GetJobs()) != 0 {
		t.Errorf("without a vector = %v, %v", res, err)
	}
}

func TestSimilarityRuleFollowsStars(t *testing.T) {
	db := openStore(t)
	client := embeddingClient(t, db)
	acme := addCompany(t, db, "acme")
	liked := addJob(t, db, acme, "liked", 3, 0)
	near := addJob(t, db, acme, "near", 2, 0)
	far := addJob(t, db, acme, "far", 1, 0)
	addVector(t, db, liked, 1, 0)
	addVector(t, db, near, 0.9, 0.436)
	addVector(t, db, far, 0, 1)
	ask := func() []string {
		return titles(listReq(t, client, &jobv1.ListJobsRequest{RuleSet: definition(similarity(0.85))}).GetJobs())
	}

	if got := ask(); len(got) != 0 {
		t.Errorf("without a star = %v, want none", got)
	}
	star(t, client, liked, true)
	got := listReq(t, client, &jobv1.ListJobsRequest{RuleSet: definition(similarity(0.85))}).GetJobs()
	if !slices.Equal(titles(got), []string{"liked", "near"}) || !got[0].GetStarred() || got[1].GetStarred() {
		t.Errorf("with a star = %v", got)
	}
	star(t, client, liked, false)
	if got := ask(); len(got) != 0 {
		t.Errorf("star removed = %v, want none", got)
	}
}

// With embeddings off, stars and similarity refuse, and a saved similarity Rule
// still loads: every Job is unknown to it.
func TestEmbeddingsOff(t *testing.T) {
	db := openStore(t)
	client := newClient(t, db)
	job := addJob(t, db, addCompany(t, db, "acme"), "one", 1, 0)

	_, starErr := client.SetJobStarred(t.Context(), connect.NewRequest(&jobv1.SetJobStarredRequest{Id: job, Starred: true}))
	_, similarErr := client.ListSimilarJobs(t.Context(), connect.NewRequest(&jobv1.ListSimilarJobsRequest{Id: job}))
	_, clusterErr := client.ListClusters(t.Context(), connect.NewRequest(&jobv1.ListClustersRequest{}))
	for _, err := range []error{starErr, similarErr, clusterErr} {
		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("error = %v, want failed precondition", err)
		}
	}

	unknownToo := similarity(0.5)
	unknownToo.IncludeUnknown = true
	id := saveSet(t, db, "with unknown", unknownToo)
	res := listReq(t, client, &jobv1.ListJobsRequest{RuleSet: &jobv1.ListJobsRequest_RuleSetId{RuleSetId: id}})
	if len(res.GetJobs()) != 1 || res.GetJobs()[0].GetMatches()[0].GetOutcome() != jobv1.RuleOutcome_RULE_OUTCOME_UNKNOWN {
		t.Errorf("jobs = %v, want one with an unknown match", res.GetJobs())
	}
}
