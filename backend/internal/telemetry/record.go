package telemetry

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// Scope names the tracers, meters and loggers of the application.
const Scope = "github.com/TheJokersThief/rexxar-jobhunter"

// Bucket boundaries in seconds, from a fast query to a slow call to an LLM.
var seconds = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300}

// Operation is one traced and timed piece of work.
type Operation struct {
	trace.Span
	histogram string
	started   time.Time
	attrs     []attribute.KeyValue
}

// Start begins a span. When histogram is not empty, End also records the
// duration in it, with attrs, so attrs must have few values.
func Start(
	ctx context.Context, span, histogram string, attrs []attribute.KeyValue, options ...trace.SpanStartOption,
) (context.Context, *Operation) {
	ctx, s := otel.Tracer(Scope).Start(ctx, span, append(options, trace.WithAttributes(attrs...))...)
	return ctx, &Operation{Span: s, histogram: histogram, started: time.Now(), attrs: attrs}
}

// Done closes the operation. Only the type of err is recorded, never its text.
func (o *Operation) Done(ctx context.Context, err error) {
	attrs := o.attrs
	if err != nil {
		kind := attribute.String("error.type", ErrorType(err))
		o.SetAttributes(kind)
		o.SetStatus(codes.Error, "")
		attrs = append(attrs[:len(attrs):len(attrs)], kind)
	}
	o.End()
	if o.histogram != "" {
		Seconds(ctx, o.histogram, time.Since(o.started), attrs...)
	}
}

// Record ends the operation like Done, for attributes that are only known at the
// end.
func (o *Operation) Record(ctx context.Context, histogram string, err error, attrs ...attribute.KeyValue) {
	o.histogram, o.attrs = histogram, attrs
	o.Done(ctx, err)
}

// Seconds records a duration.
func Seconds(ctx context.Context, name string, d time.Duration, attrs ...attribute.KeyValue) {
	h, err := otel.Meter(Scope).Float64Histogram(name,
		metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(seconds...))
	if err != nil {
		return
	}
	h.Record(context.WithoutCancel(ctx), d.Seconds(), metric.WithAttributes(attrs...))
}

// ErrorType is a value of error.type with few values: it never holds the text.
func ErrorType(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}

func attrString(key, value string) attribute.KeyValue { return attribute.String(key, value) }
