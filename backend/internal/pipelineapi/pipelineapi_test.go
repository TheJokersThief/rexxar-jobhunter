package pipelineapi_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	pipelinev1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/pipeline/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/pipeline/v1/pipelinev1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/pipelineapi"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func setup(t *testing.T) (*store.Store, pipelinev1connect.PipelineServiceClient) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mux := http.NewServeMux()
	mux.Handle(pipelineapi.Handler(db))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return db, pipelinev1connect.NewPipelineServiceClient(server.Client(), server.URL)
}

// kill claims the next item of the kind and fails it until it is dead.
func kill(t *testing.T, db *store.Store, kind, message string) {
	t.Helper()
	at := time.Now()
	for range 5 {
		item, err := db.ClaimWorkItem(t.Context(), []string{kind}, at, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.FailWorkItem(t.Context(), item.ID, message, at); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeadItemsAndRetry(t *testing.T) {
	db, client := setup(t)
	ctx := t.Context()
	now := time.Now()
	for _, key := range []string{"a", "b"} {
		if _, err := db.Enqueue(ctx, key, "{}", key, now, now); err != nil {
			t.Fatal(err)
		}
	}
	kill(t, db, "a", strings.Repeat("é", 2000))
	kill(t, db, "b", "boom")

	status, err := client.GetPipelineStatus(ctx, connect.NewRequest(&pipelinev1.GetPipelineStatusRequest{}))
	if err != nil || status.Msg.GetDeadItemCount() != 2 || status.Msg.GetQueueDepth() != 0 || status.Msg.LastPollTime != nil {
		t.Fatalf("status = %v, %v", status, err)
	}

	list := func(size int32, token string) *pipelinev1.ListDeadWorkItemsResponse {
		t.Helper()
		res, err := client.ListDeadWorkItems(ctx, connect.NewRequest(&pipelinev1.ListDeadWorkItemsRequest{PageSize: size, PageToken: token}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg
	}
	first := list(1, "")
	if len(first.GetWorkItems()) != 1 || first.GetNextPageToken() == "" {
		t.Fatalf("first = %v", first)
	}
	item := first.GetWorkItems()[0]
	if item.GetKind() != "a" || item.GetAttempts() != 5 || len([]rune(item.GetLastError())) != 500 || item.GetCreatedTime() == nil {
		t.Errorf("item = %v", item)
	}
	second := list(1, first.GetNextPageToken())
	if len(second.GetWorkItems()) != 1 || second.GetWorkItems()[0].GetKind() != "b" || second.GetNextPageToken() != "" {
		t.Errorf("second = %v", second)
	}

	retry := func(id int64) error {
		_, err := client.RetryWorkItem(ctx, connect.NewRequest(&pipelinev1.RetryWorkItemRequest{Id: id}))
		return err
	}
	if err := retry(item.GetId()); err != nil {
		t.Fatal(err)
	}
	if got := list(0, "").GetWorkItems(); len(got) != 1 {
		t.Errorf("dead = %v", got)
	}
	for id, want := range map[int64]connect.Code{
		item.GetId(): connect.CodeNotFound, 0: connect.CodeInvalidArgument, -1: connect.CodeInvalidArgument,
	} {
		if got := connect.CodeOf(retry(id)); got != want {
			t.Errorf("retry %d: %v, want %v", id, got, want)
		}
	}
	for _, req := range []*pipelinev1.ListDeadWorkItemsRequest{{PageSize: -1}, {PageToken: "!!"}} {
		_, err := client.ListDeadWorkItems(ctx, connect.NewRequest(req))
		if got := connect.CodeOf(err); got != connect.CodeInvalidArgument {
			t.Errorf("%v: %v", req, got)
		}
	}
}

func TestRerunNormalizer(t *testing.T) {
	db, client := setup(t)
	ctx := t.Context()
	c, err := db.CreateCompany(ctx, store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpsertJob(ctx, c.ID, store.FetchedJob{ExternalID: "1", Payload: []byte(`{}`)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	rerun := func(companyID int64) int32 {
		t.Helper()
		res, err := client.RerunNormalizer(ctx, connect.NewRequest(&pipelinev1.RerunNormalizerRequest{CompanyId: companyID}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.GetQueued()
	}
	// The item that the new Snapshot queued is still waiting, so nothing is added.
	if got := rerun(0); got != 0 {
		t.Errorf("queued = %d with an item waiting", got)
	}
	item, err := db.ClaimWorkItem(ctx, []string{"normalize"}, time.Now(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteWorkItem(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	if got := rerun(c.ID + 1); got != 0 {
		t.Errorf("queued = %d for another Company", got)
	}
	if got := rerun(c.ID); got != 1 {
		t.Errorf("queued = %d", got)
	}
	_, err = client.RerunNormalizer(ctx, connect.NewRequest(&pipelinev1.RerunNormalizerRequest{CompanyId: -1}))
	if got := connect.CodeOf(err); got != connect.CodeInvalidArgument {
		t.Errorf("negative id: %v", got)
	}
}
