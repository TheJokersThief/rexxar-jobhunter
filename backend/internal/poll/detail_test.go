package poll_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// detailEnv polls one job, then returns the detail item for its Snapshot.
func detailEnv(t *testing.T) (*env, store.WorkItem) {
	t.Helper()
	e := newEnv(t, store.Greenhouse)
	e.serveJobs(1)
	e.mustHandle()
	snap, err := e.s.LatestSnapshot(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	e.hits.Store(0)
	return e, store.WorkItem{Kind: "detail", Payload: fmt.Sprintf(`{"job_id":1,"snapshot_id":%d}`, snap.ID)}
}

func (e *env) serveDetail(body string) {
	e.handler.Store(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
}

func TestHostOfDetailItem(t *testing.T) {
	e, item := detailEnv(t)
	if h := e.p.HostOf(item); h != "boards-api.greenhouse.io" {
		t.Fatalf("host = %q", h)
	}
	if h := e.p.HostOf(store.WorkItem{Payload: `{"job_id":999}`}); h != "" {
		t.Fatalf("unknown job host = %q", h)
	}
}

func TestDetailFetchesAndSaves(t *testing.T) {
	e, item := detailEnv(t)
	e.serveDetail(`{"id":1,"pay":"x"}`)
	if err := e.p.HandleDetail(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	d, err := e.s.GetJobDetail(t.Context(), 1)
	if err != nil || d.SourceUpdatedAt != "2026-01-01T00:00:00Z" || string(d.Payload) != `{"id":1,"pay":"x"}` {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestDetailSkippedWhenCurrent(t *testing.T) {
	e, item := detailEnv(t)
	e.serveDetail(`{}`)
	if err := e.p.HandleDetail(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	e.hits.Store(0)
	if err := e.p.HandleDetail(t.Context(), item); err != nil || e.hits.Load() != 0 {
		t.Fatalf("err = %v hits = %d", err, e.hits.Load())
	}
}

// A detail item that failed after the save is retried and finds the detail
// current, so that path must queue the normalize item too.
func TestDetailQueuesNormalize(t *testing.T) {
	e, item := detailEnv(t)
	e.serveDetail(`{}`)
	claim := func() (n int) {
		for {
			it, err := e.s.ClaimWorkItem(t.Context(), []string{"normalize"}, e.now, time.Hour)
			if err != nil {
				return n
			}
			if err := e.s.CompleteWorkItem(t.Context(), it.ID); err != nil {
				t.Fatal(err)
			}
			n++
		}
	}
	claim()
	for _, run := range []string{"fetch", "already current"} {
		if err := e.p.HandleDetail(t.Context(), item); err != nil {
			t.Fatal(err)
		}
		if n := claim(); n != 1 {
			t.Errorf("%s: normalize items = %d, want 1", run, n)
		}
	}
}

func TestDetailRefetchOnUpdate(t *testing.T) {
	e, item := detailEnv(t)
	if err := e.s.SaveJobDetail(t.Context(), 1, "2025-01-01T00:00:00Z", []byte(`{"v":0}`), e.now); err != nil {
		t.Fatal(err)
	}
	e.serveDetail(`{"v":1}`)
	if err := e.p.HandleDetail(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	d, _ := e.s.GetJobDetail(t.Context(), 1)
	if d.SourceUpdatedAt != "2026-01-01T00:00:00Z" || string(d.Payload) != `{"v":1}` {
		t.Fatalf("%+v", d)
	}
}

func TestDetailStaleSnapshot(t *testing.T) {
	e, _ := detailEnv(t)
	e.serveDetail(`{}`)
	item := store.WorkItem{Payload: `{"job_id":1,"snapshot_id":999}`}
	if err := e.p.HandleDetail(t.Context(), item); err != nil || e.hits.Load() != 0 {
		t.Fatalf("err = %v hits = %d", err, e.hits.Load())
	}
}

func TestDetail404IsDropped(t *testing.T) {
	e, item := detailEnv(t)
	e.serveStatus(404)
	if err := e.p.HandleDetail(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.GetJobDetail(t.Context(), 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestDetail429Retries(t *testing.T) {
	e, item := detailEnv(t)
	e.serveStatus(429, "Retry-After", "30")
	err := e.p.HandleDetail(t.Context(), item)
	var ra *queue.RetryAfterError
	if !errors.As(err, &ra) || ra.After != 30*time.Second {
		t.Fatalf("err = %v", err)
	}
}

func TestDetail500IsError(t *testing.T) {
	e, item := detailEnv(t)
	e.serveStatus(500)
	err := e.p.HandleDetail(t.Context(), item)
	if err == nil || errors.Is(err, ats.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestDetailSkipsClosedJob(t *testing.T) {
	e, item := detailEnv(t)
	e.serveJobs(0)
	e.mustHandle()
	e.hits.Store(0)
	e.serveDetail(`{}`)
	if err := e.p.HandleDetail(t.Context(), item); err != nil || e.hits.Load() != 0 {
		t.Fatalf("err = %v hits = %d", err, e.hits.Load())
	}
}
