package assessapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	assessv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/assess/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/assess/v1/assessv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assess"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assessapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type unusedProvider struct{}

func (unusedProvider) Assess(context.Context, assess.Input) (assess.Output, error) {
	panic("a call to the API must not call the provider")
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func addJob(t *testing.T, db *store.Store) int64 {
	t.Helper()
	company, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := db.UpsertJob(t.Context(), company.ID, store.FetchedJob{ExternalID: "1", Payload: []byte(`{}`)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return res.JobID
}

func serve(t *testing.T, db *store.Store, service *assess.Service, jobs []int64) assessv1connect.AssessServiceClient {
	t.Helper()
	ruleSets := func(context.Context, int64) ([]int64, error) { return jobs, nil }
	mux := http.NewServeMux()
	mux.Handle(assessapi.Handler(db, service, ruleSets))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return assessv1connect.NewAssessServiceClient(server.Client(), server.URL)
}

func service(db *store.Store) *assess.Service {
	return &assess.Service{Store: db, Provider: unusedProvider{}, ModelKey: "m", RunCap: 5, Now: time.Now}
}

func TestWithoutAnLLMEveryCallIsRefused(t *testing.T) {
	db := openStore(t)
	id := addJob(t, db)
	client := serve(t, db, nil, []int64{id})
	ctx := t.Context()

	_, overview := client.GetOverview(ctx, connect.NewRequest(&assessv1.GetOverviewRequest{}))
	_, goals := client.SetGoals(ctx, connect.NewRequest(&assessv1.SetGoalsRequest{Goals: "g"}))
	_, get := client.GetAssessment(ctx, connect.NewRequest(&assessv1.GetAssessmentRequest{JobId: id}))
	_, one := client.AssessJob(ctx, connect.NewRequest(&assessv1.AssessJobRequest{JobId: id}))
	_, many := client.AssessRuleSet(ctx, connect.NewRequest(&assessv1.AssessRuleSetRequest{}))
	for i, err := range []error{overview, goals, get, one, many} {
		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("call %d: %v", i, err)
		}
	}
	if n, err := db.AssessWaiting(ctx); err != nil || n != 0 {
		t.Fatalf("%d work items (%v)", n, err)
	}
	if saved, err := db.Goals(ctx); err != nil || saved != "" {
		t.Fatalf("goals %q %v", saved, err)
	}
}

func TestAssess(t *testing.T) {
	db := openStore(t)
	id := addJob(t, db)
	client := serve(t, db, service(db), []int64{id})
	ctx := t.Context()
	one := connect.NewRequest(&assessv1.AssessJobRequest{JobId: id})

	if _, err := client.AssessJob(ctx, one); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("without Goals: %v", err)
	}
	for _, goals := range []string{strings.Repeat("a", 8001)} {
		_, err := client.SetGoals(ctx, connect.NewRequest(&assessv1.SetGoalsRequest{Goals: goals}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("long Goals: %v", err)
		}
	}
	if _, err := client.SetGoals(ctx, connect.NewRequest(&assessv1.SetGoalsRequest{Goals: "remote"})); err != nil {
		t.Fatal(err)
	}
	missing := connect.NewRequest(&assessv1.AssessJobRequest{JobId: id + 1})
	if _, err := client.AssessJob(ctx, missing); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("unknown Job: %v", err)
	}

	var queued []int32
	for range 2 {
		res, err := client.AssessRuleSet(ctx, connect.NewRequest(&assessv1.AssessRuleSetRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		queued = append(queued, res.Msg.GetQueued())
	}
	if !slices.Equal(queued, []int32{1, 0}) {
		t.Fatalf("queued %v", queued)
	}
	got, err := client.GetAssessment(ctx, connect.NewRequest(&assessv1.GetAssessmentRequest{JobId: id}))
	if err != nil || !got.Msg.GetQueued() || got.Msg.GetAssessment() != nil {
		t.Fatalf("assessment %v %v", got, err)
	}

	if err := db.SaveFailedAssessment(ctx, id, "boom at /Users/someone/file", time.Now()); err != nil {
		t.Fatal(err)
	}
	overview, err := client.GetOverview(ctx, connect.NewRequest(&assessv1.GetOverviewRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	msg := overview.Msg
	if msg.GetGoals() != "remote" || msg.GetRunCap() != 5 || msg.GetWaiting() != 1 ||
		len(msg.GetFailed()) != 1 || msg.GetFailed()[0].GetError() != "boom at [path]" {
		t.Fatalf("overview %v", msg)
	}
}
