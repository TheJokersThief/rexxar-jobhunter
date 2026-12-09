package queue_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
)

func TestBackoffSchedule(t *testing.T) {
	base := 30 * time.Second
	maxDelay := time.Hour

	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 30 * time.Second},
		{1, 30 * time.Second},
		{2, time.Minute},
		{3, 2 * time.Minute},
		{7, 32 * time.Minute},
		{8, time.Hour},
		{20, time.Hour},
	}

	for _, tc := range cases {
		if got := queue.Backoff(tc.attempt, base, maxDelay); got != tc.want {
			t.Errorf("Backoff(%d) = %s, want %s", tc.attempt, got, tc.want)
		}
	}
}

func TestBackoffNoOverflow(t *testing.T) {
	base := 30 * time.Second
	maxDelay := time.Hour

	for _, attempt := range []int{1000, math.MaxInt} {
		if got := queue.Backoff(attempt, base, maxDelay); got != maxDelay {
			t.Errorf("Backoff(%d) = %s, want cap %s", attempt, got, maxDelay)
		}
	}
}

func TestRetryAfterErrorUnwrap(t *testing.T) {
	inner := errors.New("rate limited")
	var err error = &queue.RetryAfterError{After: 5 * time.Minute, Err: inner}

	if !errors.Is(err, inner) {
		t.Fatalf("errors.Is did not find wrapped error")
	}

	var rae *queue.RetryAfterError
	if !errors.As(err, &rae) {
		t.Fatalf("errors.As did not find *RetryAfterError")
	}
	if rae.After != 5*time.Minute {
		t.Errorf("After = %s, want 5m0s", rae.After)
	}
}
