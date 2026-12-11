package queue

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Handler processes one claimed work item. It must be idempotent: a crash or
// an expired lease makes the item run again.
type Handler func(ctx context.Context, item store.WorkItem) error

// Config tunes a Runner.
type Config struct {
	Workers      int
	Lease        time.Duration
	PollInterval time.Duration
	PerHost      int
	BackoffBase  time.Duration
	BackoffMax   time.Duration
	Now          func() time.Time
}

type registration struct {
	handler Handler
	hostOf  func(item store.WorkItem) string
}

// Runner claims work items and runs the handler registered for their kind.
type Runner struct {
	store    *store.Store
	cfg      Config
	limiter  *HostLimiter
	mu       sync.RWMutex
	handlers map[string]registration
}

// New returns a Runner. Zero Config values get defaults.
func New(s *store.Store, cfg Config) *Runner {
	if cfg.Workers < 1 {
		cfg.Workers = 1
	}
	if cfg.Lease <= 0 {
		cfg.Lease = 5 * time.Minute
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = time.Second
	}
	if cfg.PerHost < 1 {
		cfg.PerHost = 1
	}
	if cfg.BackoffBase <= 0 {
		cfg.BackoffBase = 30 * time.Second
	}
	if cfg.BackoffMax <= 0 {
		cfg.BackoffMax = time.Hour
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	return &Runner{
		store:    s,
		cfg:      cfg,
		limiter:  NewHostLimiter(cfg.PerHost),
		handlers: map[string]registration{},
	}
}

// Handle registers h for kind. hostOf names the host an item talks to, so the
// per-host limit applies; nil means no host limit.
func (r *Runner) Handle(kind string, h Handler, hostOf func(item store.WorkItem) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[kind] = registration{handler: h, hostOf: hostOf}
}

// RunOnce claims one due item and processes it. It returns false when
// nothing is due.
func (r *Runner) RunOnce(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r.mu.RLock()
	kinds := make([]string, 0, len(r.handlers))
	for k := range r.handlers {
		kinds = append(kinds, k)
	}
	r.mu.RUnlock()

	item, err := r.store.ClaimWorkItem(ctx, kinds, r.cfg.Now(), r.cfg.Lease)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	r.mu.RLock()
	reg := r.handlers[item.Kind]
	r.mu.RUnlock()

	options := []trace.SpanStartOption{trace.WithSpanKind(trace.SpanKindConsumer)}
	// The link leads to what queued the item.
	if link := r.store.EnqueuedBy(item); link.IsValid() {
		options = append(options, trace.WithLinks(trace.Link{SpanContext: link}))
	}
	ctx, op := telemetry.Start(ctx, "process "+item.Kind, "messaging.process.duration", []attribute.KeyValue{
		attribute.String("messaging.system", "rexxar"),
		attribute.String("messaging.operation.name", "process"),
		attribute.String("messaging.operation.type", "process"),
		attribute.String("messaging.destination.name", item.Kind),
	}, options...)
	op.SetAttributes(attribute.Int64("messaging.message.id", item.ID), attribute.Int64("rexxar.queue.attempt", item.Attempts))

	herr := r.invoke(ctx, reg, item)
	defer op.Done(ctx, herr)

	// Record the outcome even when ctx is cancelled, or the item would sit
	// leased until the lease expires.
	fin := context.WithoutCancel(ctx)
	if herr == nil {
		r.store.ForgetLink(item)
		return true, r.store.CompleteWorkItem(fin, item.ID)
	}
	retryAt := r.cfg.Now().Add(Backoff(int(item.Attempts), r.cfg.BackoffBase, r.cfg.BackoffMax))
	var ra *RetryAfterError
	if errors.As(herr, &ra) {
		retryAt = r.cfg.Now().Add(ra.After)
	}
	dead, err := r.store.FailWorkItem(fin, item.ID, herr.Error(), retryAt)
	if err != nil {
		return true, err
	}
	if dead {
		r.store.ForgetLink(item)
	}
	return true, nil
}

// invoke runs the handler under the host limit and turns a panic into an error.
func (r *Runner) invoke(ctx context.Context, reg registration, item store.WorkItem) (err error) {
	if reg.hostOf != nil {
		if host := reg.hostOf(item); host != "" {
			release, aerr := r.limiter.Acquire(ctx, host)
			if aerr != nil {
				return aerr
			}
			defer release()
		}
	}
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return reg.handler(ctx, item)
}

// Run starts the workers and blocks until ctx is cancelled and every
// in-flight handler has returned.
func (r *Runner) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	for i := 0; i < r.cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.work(ctx)
		}()
	}
	wg.Wait()
	return nil
}

func (r *Runner) work(ctx context.Context) {
	for ctx.Err() == nil {
		processed, err := r.RunOnce(ctx)
		if err == nil && processed {
			continue
		}
		timer := time.NewTimer(r.cfg.PollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
