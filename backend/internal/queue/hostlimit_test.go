package queue_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
)

const testHost = "boards-api.greenhouse.io"

func TestLimiterCtxCancel(t *testing.T) {
	l := queue.NewHostLimiter(1)
	release, err := l.Acquire(t.Context(), testHost)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	defer release()

	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() {
		_, err := l.Acquire(ctx, testHost)
		errc <- err
	}()

	cancel()

	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("blocked Acquire returned %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("blocked Acquire did not return after ctx was cancelled")
	}
}

func TestLimiterReleaseTwice(t *testing.T) {
	l := queue.NewHostLimiter(2)

	r1, err := l.Acquire(t.Context(), testHost)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	r2, err := l.Acquire(t.Context(), testHost)
	if err != nil {
		t.Fatalf("second Acquire: %v", err)
	}

	r1()
	r1()

	// Only one slot was freed, so exactly one more Acquire succeeds.
	r3, err := l.Acquire(t.Context(), testHost)
	if err != nil {
		t.Fatalf("Acquire into the freed slot: %v", err)
	}

	blockedCtx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := l.Acquire(blockedCtx, testHost); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Acquire after double release returned %v, want DeadlineExceeded", err)
	}

	r2()
	r3()
}

func TestLimiterReleaseUnblocksWaiter(t *testing.T) {
	l := queue.NewHostLimiter(1)
	release, err := l.Acquire(t.Context(), testHost)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}

	errc := make(chan error, 1)
	go func() {
		r, err := l.Acquire(t.Context(), testHost)
		if err == nil {
			r()
		}
		errc <- err
	}()

	release()

	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("waiting Acquire returned %v after release", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("waiting Acquire did not proceed after release")
	}
}

func TestLimiterHostsIndependent(t *testing.T) {
	l := queue.NewHostLimiter(1)
	release, err := l.Acquire(t.Context(), "a.example")
	if err != nil {
		t.Fatalf("Acquire a.example: %v", err)
	}
	defer release()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	releaseB, err := l.Acquire(ctx, "b.example")
	if err != nil {
		t.Fatalf("Acquire b.example blocked behind a.example: %v", err)
	}
	releaseB()
}
