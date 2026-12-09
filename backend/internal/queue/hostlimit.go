package queue

import (
	"context"
	"sync"
)

// HostLimiter caps the number of concurrent operations against each host.
// Each host gets its own semaphore, so a slow host does not block others.
type HostLimiter struct {
	perHost int

	mu    sync.Mutex
	slots map[string]chan struct{}
}

// NewHostLimiter returns a limiter that allows perHost concurrent holders
// per host. A perHost below 1 is treated as 1 so Acquire can never block forever.
func NewHostLimiter(perHost int) *HostLimiter {
	if perHost < 1 {
		perHost = 1
	}
	return &HostLimiter{perHost: perHost, slots: make(map[string]chan struct{})}
}

// Acquire blocks until a slot for host is free or ctx is done. The returned
// release frees the slot. Calling release more than once frees it only once.
func (l *HostLimiter) Acquire(ctx context.Context, host string) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ch := l.semaphore(host)
	select {
	case ch <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	var once sync.Once
	return func() {
		once.Do(func() { <-ch })
	}, nil
}

func (l *HostLimiter) semaphore(host string) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()

	ch, ok := l.slots[host]
	if !ok {
		ch = make(chan struct{}, l.perHost)
		l.slots[host] = ch
	}
	return ch
}
