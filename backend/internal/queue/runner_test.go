package queue_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newRunner(t *testing.T, cfg queue.Config) (*queue.Runner, *store.Store, *clock) {
	t.Helper()
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	c := &clock{t: t0}
	cfg.Now = c.now
	if cfg.Lease == 0 {
		cfg.Lease = 10 * time.Minute
	}
	if cfg.BackoffBase == 0 {
		cfg.BackoffBase = 30 * time.Second
	}
	if cfg.BackoffMax == 0 {
		cfg.BackoffMax = time.Hour
	}
	return queue.New(s, cfg), s, c
}

func enqueue(t *testing.T, s *store.Store, kind, key string) {
	t.Helper()
	if _, err := s.Enqueue(t.Context(), kind, "{}", key, t0, t0); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerCompletesItem(t *testing.T) {
	r, s, _ := newRunner(t, queue.Config{})
	enqueue(t, s, "poll", "a")
	r.Handle("poll", func(context.Context, store.WorkItem) error { return nil }, nil)

	if ok, err := r.RunOnce(t.Context()); !ok || err != nil {
		t.Fatalf("RunOnce = %v, %v", ok, err)
	}
	if ok, err := r.RunOnce(t.Context()); ok || err != nil {
		t.Fatalf("second RunOnce = %v, %v; want false, nil", ok, err)
	}
}

func TestRunnerRetryTiming(t *testing.T) {
	cases := []struct {
		name string
		err  error
		wait time.Duration
	}{
		{"backoff", errors.New("x"), 30 * time.Second},
		{"retry after", &queue.RetryAfterError{After: 2 * time.Minute, Err: errors.New("slow")}, 2 * time.Minute},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, s, c := newRunner(t, queue.Config{})
			enqueue(t, s, "poll", "a")
			r.Handle("poll", func(context.Context, store.WorkItem) error { return tc.err }, nil)
			if ok, err := r.RunOnce(t.Context()); !ok || err != nil {
				t.Fatalf("RunOnce = %v, %v", ok, err)
			}
			c.advance(tc.wait - time.Second)
			if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, c.now(), time.Minute); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("claimed early: %v", err)
			}
			c.advance(time.Second)
			item, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, c.now(), time.Minute)
			if err != nil {
				t.Fatalf("not claimable after wait: %v", err)
			}
			if item.Attempts != 2 || item.LastError == "" {
				t.Fatalf("item = %+v", item)
			}
		})
	}
}

func TestRunnerDeadAfterMaxAttempts(t *testing.T) {
	r, s, c := newRunner(t, queue.Config{BackoffBase: time.Second, BackoffMax: time.Second})
	enqueue(t, s, "poll", "a")
	r.Handle("poll", func(context.Context, store.WorkItem) error { return errors.New("boom") }, nil)
	for i := 0; i < 5; i++ {
		if ok, err := r.RunOnce(t.Context()); !ok || err != nil {
			t.Fatalf("attempt %d: %v, %v", i+1, ok, err)
		}
		c.advance(time.Minute)
	}
	dead, err := s.ListDeadWorkItems(t.Context())
	if err != nil || len(dead) != 1 || dead[0].LastError != "boom" {
		t.Fatalf("dead = %+v, %v", dead, err)
	}
}

func TestRunnerCrashRecovery(t *testing.T) {
	r, s, c := newRunner(t, queue.Config{Lease: 10 * time.Minute})
	enqueue(t, s, "poll", "a")
	// A crashed worker claimed the item and never finished it.
	if _, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, c.now(), 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	var runs atomic.Int32
	r.Handle("poll", func(context.Context, store.WorkItem) error { runs.Add(1); return nil }, nil)

	c.advance(9 * time.Minute)
	if ok, _ := r.RunOnce(t.Context()); ok {
		t.Fatal("item processed before lease expired")
	}
	c.advance(2 * time.Minute)
	if ok, err := r.RunOnce(t.Context()); !ok || err != nil {
		t.Fatalf("RunOnce after lease = %v, %v", ok, err)
	}
	if runs.Load() != 1 {
		t.Fatalf("runs = %d", runs.Load())
	}
}

func TestRunnerHostLimitSerialises(t *testing.T) {
	r, s, _ := newRunner(t, queue.Config{Workers: 2, PerHost: 1, PollInterval: time.Millisecond})
	enqueue(t, s, "poll", "a")
	enqueue(t, s, "poll", "b")

	var cur, peak, done atomic.Int32
	r.Handle("poll", func(context.Context, store.WorkItem) error {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond) // widen the overlap window a missing limit would expose
		cur.Add(-1)
		done.Add(1)
		return nil
	}, func(store.WorkItem) string { return "boards.example.com" })

	ctx, cancel := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() { _ = r.Run(ctx); close(finished) }()
	deadline := time.After(10 * time.Second)
	for done.Load() < 2 {
		select {
		case <-deadline:
			t.Fatal("items not processed")
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	<-finished
	if peak.Load() != 1 {
		t.Fatalf("peak concurrency = %d, want 1", peak.Load())
	}
}

func TestRunnerUnknownKindNotClaimed(t *testing.T) {
	r, s, c := newRunner(t, queue.Config{})
	enqueue(t, s, "other", "a")
	r.Handle("poll", func(context.Context, store.WorkItem) error { return nil }, nil)
	if ok, err := r.RunOnce(t.Context()); ok || err != nil {
		t.Fatalf("RunOnce = %v, %v; want false, nil", ok, err)
	}
	// Still queued, with no attempt recorded.
	item, err := s.ClaimWorkItem(t.Context(), []string{"other"}, c.now(), time.Minute)
	if err != nil || item.Attempts != 1 {
		t.Fatalf("item = %+v, %v", item, err)
	}
}

func TestRunnerRunStopsOnCancel(t *testing.T) {
	r, s, _ := newRunner(t, queue.Config{PollInterval: time.Millisecond})
	enqueue(t, s, "poll", "a")
	started := make(chan struct{})
	release := make(chan struct{})
	var finishedHandler atomic.Bool
	r.Handle("poll", func(context.Context, store.WorkItem) error {
		close(started)
		<-release
		finishedHandler.Store(true)
		return nil
	}, nil)

	ctx, cancel := context.WithCancel(t.Context())
	returned := make(chan struct{})
	go func() { _ = r.Run(ctx); close(returned) }()
	<-started
	cancel()
	select {
	case <-returned:
		t.Fatal("Run returned while a handler was in flight")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after handler finished")
	}
	if !finishedHandler.Load() {
		t.Fatal("handler did not finish")
	}
}

func TestRunnerHandlerPanicIsFailure(t *testing.T) {
	r, s, c := newRunner(t, queue.Config{})
	enqueue(t, s, "poll", "a")
	r.Handle("poll", func(context.Context, store.WorkItem) error { panic("kaboom") }, nil)
	if ok, err := r.RunOnce(t.Context()); !ok || err != nil {
		t.Fatalf("RunOnce = %v, %v", ok, err)
	}
	c.advance(time.Hour)
	item, err := s.ClaimWorkItem(t.Context(), []string{"poll"}, c.now(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(item.LastError, "kaboom") {
		t.Fatalf("last_error = %q", item.LastError)
	}
}
