package queue

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

// The kinds that report zero when they have no work.
var knownKinds = []string{"poll", "detail", "normalize", store.AssessKind, store.EmbedKind}

// ObserveDepth reports for each kind how many items wait or run, and for how long
// the oldest due one waits. The returned function stops it.
func ObserveDepth(s *store.Store) (stop func()) {
	meter := otel.Meter(telemetry.Scope)
	depth, derr := meter.Int64ObservableGauge("rexxar.queue.depth", metric.WithUnit("{item}"))
	age, aerr := meter.Float64ObservableGauge("rexxar.queue.oldest_age", metric.WithUnit("s"))
	if derr != nil || aerr != nil {
		return func() {}
	}
	registration, err := meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		now := time.Now()
		depths, err := s.QueueDepths(ctx, now)
		if err != nil {
			return err
		}
		found := map[string]store.KindDepth{}
		for _, d := range depths {
			found[d.Kind] = d
		}
		for _, kind := range knownKinds {
			attrs := metric.WithAttributes(attribute.String("messaging.destination.name", kind))
			o.ObserveInt64(depth, found[kind].Count, attrs)
			waited := 0.0
			if oldest := found[kind].OldestDue; !oldest.IsZero() {
				waited = now.Sub(oldest).Seconds()
			}
			o.ObserveFloat64(age, waited, attrs)
		}
		return nil
	}, depth, age)
	if err != nil {
		return func() {}
	}
	return func() { _ = registration.Unregister() }
}
