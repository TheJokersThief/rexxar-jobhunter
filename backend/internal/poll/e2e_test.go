package poll_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type e2eBoard struct {
	mu      sync.Mutex
	updated map[int]string // job id -> updated_at; a missing id is not served
	titles  map[int]string // job id -> title; a missing id has the default title
	fail    bool
	listed  int
}

func (b *e2eBoard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.URL.Path == "/v1/boards/acme/jobs" {
		b.listed++
	}
	if b.fail {
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	if r.URL.Path == "/v1/boards/acme/jobs" {
		var items []string
		for id := 1; id <= 3; id++ {
			if u, ok := b.updated[id]; ok {
				title := fmt.Sprintf("Engineer %d", id)
				if override, ok := b.titles[id]; ok {
					title = override
				}
				items = append(items, fmt.Sprintf(`{"id":%d,"absolute_url":"https://x/%d","updated_at":%q,"title":%q,"content":"&lt;p&gt;Build %d&lt;/p&gt;"}`, id, id, u, title, id))
			}
		}
		_, _ = fmt.Fprintf(w, `{"jobs":[%s],"meta":{"total":%d}}`, strings.Join(items, ","), len(items))
		return
	}
	var id int
	if _, err := fmt.Sscanf(r.URL.Path, "/v1/boards/acme/jobs/%d", &id); err != nil {
		http.NotFound(w, r)
		return
	}
	u, ok := b.updated[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = fmt.Fprintf(w, `{"id":%d,"updated_at":%q,"pay_input_ranges":[{"min_cents":100000,"max_cents":200000,"currency_type":"USD"}]}`, id, u)
}

type e2eEnv struct {
	s      *store.Store
	board  *e2eBoard
	runner *queue.Runner
	sched  *queue.Scheduler
	now    time.Time
}

func newE2E(t *testing.T) *e2eEnv {
	t.Helper()
	s, err := store.Open(t.Context(), t.TempDir()+"/e2e.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	e := &e2eEnv{s: s, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	e.board = &e2eBoard{updated: map[int]string{1: "u1", 2: "u2", 3: "u3"}}
	srv := httptest.NewServer(e.board)
	t.Cleanup(srv.Close)
	clock := func() time.Time { return e.now }

	p := poll.NewPoller(s, &ats.Client{BaseURL: srv.URL})
	p.Now = clock
	e.runner = queue.New(s, queue.Config{Now: clock})
	e.runner.Handle("poll", p.HandlePoll, p.HostOf)
	e.runner.Handle("detail", p.HandleDetail, p.HostOf)
	e.sched = queue.NewScheduler(s, queue.ScheduleConfig{DefaultInterval: time.Hour, Jitter: 0, Now: clock})
	if _, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"}); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *e2eEnv) tickAndDrain(t *testing.T) {
	t.Helper()
	if _, err := e.sched.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	e.drain(t)
}

func (e *e2eEnv) drain(t *testing.T) {
	t.Helper()
	for i := 0; i < 100; i++ {
		ran, err := e.runner.RunOnce(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !ran {
			return
		}
	}
	t.Fatal("runner did not go idle")
}

// claimNormalize counts queued normalize items; no handler is registered for
// them, so claiming is a read-only count for this test.
func (e *e2eEnv) claimNormalize(ctx context.Context, t *testing.T) int {
	t.Helper()
	n := 0
	for {
		_, err := e.s.ClaimWorkItem(ctx, []string{"normalize"}, e.now, 1000*time.Hour)
		if err != nil {
			return n
		}
		n++
	}
}

func TestE2EPollClosesAndDetails(t *testing.T) {
	e := newE2E(t)
	ctx := t.Context()
	e.tickAndDrain(t)

	for id := int64(1); id <= 3; id++ {
		job, err := e.s.GetJob(ctx, id)
		if err != nil || job.State != "open" {
			t.Fatalf("job %d = %+v, %v", id, job, err)
		}
		d, err := e.s.GetJobDetail(ctx, id)
		if err != nil || d.SourceUpdatedAt != fmt.Sprintf("u%d", id) {
			t.Fatalf("detail %d = %+v, %v", id, d, err)
		}
	}
	if n := e.claimNormalize(ctx, t); n != 6 {
		t.Fatalf("normalize items = %d, want 6", n)
	}
	snapBefore, _ := e.s.LatestSnapshot(ctx, 1)

	e.board.mu.Lock()
	e.board.updated[1] = "u1b"
	delete(e.board.updated, 3)
	e.board.mu.Unlock()
	e.now = e.now.Add(2 * time.Hour)
	e.tickAndDrain(t)

	if job, _ := e.s.GetJob(ctx, 3); job.State != "closed" {
		t.Errorf("job 3 state = %q, want closed", job.State)
	}
	if job, _ := e.s.GetJob(ctx, 2); job.State != "open" {
		t.Errorf("job 2 state = %q, want open", job.State)
	}
	snapAfter, _ := e.s.LatestSnapshot(ctx, 1)
	if snapAfter.ID == snapBefore.ID {
		t.Error("job 1 has no new snapshot")
	}
	if d, _ := e.s.GetJobDetail(ctx, 1); d.SourceUpdatedAt != "u1b" {
		t.Errorf("detail 1 updated_at = %q, want u1b", d.SourceUpdatedAt)
	}
	if n := e.claimNormalize(ctx, t); n != 2 {
		t.Errorf("new normalize items = %d, want 2", n)
	}
}

func TestE2ERevertedPostingIsDetailedAgain(t *testing.T) {
	e := newE2E(t)
	ctx := t.Context()
	e.tickAndDrain(t)
	e.claimNormalize(ctx, t)

	for _, updated := range []string{"u1b", "u1"} {
		before, _ := e.s.LatestSnapshot(ctx, 1)
		e.board.mu.Lock()
		e.board.updated[1] = updated
		e.board.mu.Unlock()
		e.now = e.now.Add(2 * time.Hour)
		e.tickAndDrain(t)

		if after, _ := e.s.LatestSnapshot(ctx, 1); after.ID == before.ID {
			t.Errorf("%s: no new snapshot", updated)
		}
		if d, _ := e.s.GetJobDetail(ctx, 1); d.SourceUpdatedAt != updated {
			t.Errorf("detail updated_at = %q, want %q", d.SourceUpdatedAt, updated)
		}
		if n := e.claimNormalize(ctx, t); n != 2 {
			t.Errorf("%s: new normalize items = %d, want 2", updated, n)
		}
	}
}

func TestE2EFailedPollClosesNothing(t *testing.T) {
	e := newE2E(t)
	ctx := t.Context()
	e.tickAndDrain(t)

	e.board.mu.Lock()
	e.board.fail = true
	before := e.board.listed
	e.board.mu.Unlock()
	e.now = e.now.Add(2 * time.Hour)
	e.tickAndDrain(t)

	// The failed item is not due until its backoff passes, so the board was hit once.
	e.board.mu.Lock()
	if e.board.listed != before+1 {
		t.Fatalf("list calls = %d, want %d", e.board.listed, before+1)
	}
	e.board.mu.Unlock()

	e.now = e.now.Add(10 * time.Minute)
	e.drain(t)
	e.board.mu.Lock()
	if e.board.listed != before+2 {
		t.Errorf("list calls after backoff = %d, want %d (item retried)", e.board.listed, before+2)
	}
	e.board.mu.Unlock()

	for id := int64(1); id <= 3; id++ {
		if job, err := e.s.GetJob(ctx, id); err != nil || job.State != "open" {
			t.Errorf("job %d = %+v, %v; want open", id, job, err)
		}
	}
}
