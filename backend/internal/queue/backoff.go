// Package queue runs the SQLite-backed work queue: backoff, per-host limits, a worker pool and a scheduler.
package queue

import (
	"fmt"
	"time"
)

// Backoff returns the delay before retry number attempt. The delay doubles
// from base for each attempt after the first and never exceeds maxDelay. The
// doubling stops at maxDelay, so very large attempt values cannot overflow.
func Backoff(attempt int, base time.Duration, maxDelay time.Duration) time.Duration {
	d := base
	for i := 1; i < attempt && d > 0 && d < maxDelay; i++ {
		if d > maxDelay/2 {
			return maxDelay
		}
		d *= 2
	}
	if d > maxDelay {
		return maxDelay
	}
	return d
}

// RetryAfterError asks the queue to retry the item after a fixed delay
// instead of the computed backoff.
type RetryAfterError struct {
	After time.Duration
	Err   error
}

func (e *RetryAfterError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("retry after %s", e.After)
	}
	return fmt.Sprintf("retry after %s: %v", e.After, e.Err)
}

func (e *RetryAfterError) Unwrap() error {
	return e.Err
}
