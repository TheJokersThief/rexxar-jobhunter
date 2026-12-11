package telemetry_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

type keptSpans struct{ *tracetest.InMemoryExporter }

func (keptSpans) Shutdown(context.Context) error { return nil }

// The local store has every trace, whatever the sampler of the export says,
// without the calls that only refresh a screen.
func TestLocalStore(t *testing.T) {
	for _, name := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "OTEL_SDK_DISABLED",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("OTEL_TRACES_SAMPLER", "always_off")
	db, err := store.OpenTelemetry(t.Context(), filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	exported := keptSpans{tracetest.NewInMemoryExporter()}
	tel := telemetry.Setup(t.Context(), telemetry.Config{
		Local: db, SpanExporters: []sdktrace.SpanExporter{exported},
	})
	log := slog.New(tel.LogHandler(slog.NewTextHandler(io.Discard, nil)))

	call := func(rpc string, failure error) {
		ctx, root := telemetry.Start(context.Background(), "POST /rexxar.*", "", nil)
		inner, op := telemetry.Start(ctx, rpc, "", nil)
		if failure != nil {
			log.ErrorContext(inner, "it failed", "error", failure)
		}
		op.Done(inner, failure)
		root.Done(ctx, nil)
	}
	asset, op := telemetry.Start(context.Background(), "GET /", "", nil)
	op.Done(asset, nil)
	call("rexxar.job.v1.JobService/ListJobs", nil)
	call("rexxar.system.v1.SystemService/GetStatus", nil)
	call("rexxar.telemetry.v1.TelemetryService/ListTraces", nil)
	call("rexxar.pipeline.v1.PipelineService/GetPipelineStatus", errors.New("CANARY"))

	meter := otel.Meter(telemetry.Scope)
	calls, err := meter.Float64Histogram("rpc.server.call.duration")
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"rexxar.job.v1.JobService/ListJobs", "rexxar.system.v1.SystemService/GetStatus"} {
		calls.Record(t.Context(), 0.2, metric.WithAttributes(attribute.String("rpc.method", method)))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tel.Shutdown(ctx)

	if n := len(exported.GetSpans()); n != 0 {
		t.Errorf("%d spans were exported past the sampler", n)
	}
	traces, err := db.Traces(t.Context(), telemetry.TraceFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tr := range traces {
		got = append(got, tr.Operation)
	}
	want := "rexxar.pipeline.v1.PipelineService/GetPipelineStatus,rexxar.job.v1.JobService/ListJobs"
	if strings.Join(got, ",") != want {
		t.Fatalf("operations %v", got)
	}
	failed, _, err := db.Trace(t.Context(), traces[0].ID)
	if err != nil || !failed.Trace.Error || len(failed.Spans) != 2 || len(failed.Logs) != 1 {
		t.Errorf("failed trace %+v %v", failed, err)
	}
	points, err := db.Points(t.Context(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, p := range points {
		if p.Name == "rpc.server.call.duration" {
			labels = append(labels, p.Label)
		}
	}
	if strings.Join(labels, ",") != "rexxar.job.v1.JobService/ListJobs" {
		t.Errorf("metric labels %v", labels)
	}
}

// A database that is gone must not stop or slow the server.
func TestLocalStoreDropsAndDoesNotBlock(t *testing.T) {
	t.Setenv("OTEL_SDK_DISABLED", "")
	db, err := store.OpenTelemetry(t.Context(), filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	tel := telemetry.Setup(t.Context(), telemetry.Config{Local: db})
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	for range 20_000 {
		ctx, op := telemetry.Start(context.Background(), "work", "", nil)
		op.Done(ctx, nil)
	}
	if d := time.Since(started); d > 5*time.Second {
		t.Errorf("recording took %s", d)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tel.Shutdown(ctx)
}

// A client chooses the path and the agent of a request, so a stored value has a
// largest size.
func TestLocalStoreCutsLongValues(t *testing.T) {
	t.Setenv("OTEL_SDK_DISABLED", "")
	db, err := store.OpenTelemetry(t.Context(), filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tel := telemetry.Setup(t.Context(), telemetry.Config{Local: db})
	_, op := telemetry.Start(context.Background(), "work", "", []attribute.KeyValue{
		attribute.String("url.path", strings.Repeat("é", 100_000)),
	})
	op.End()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tel.Shutdown(ctx)
	traces, err := db.Traces(t.Context(), telemetry.TraceFilter{Limit: 1})
	if err != nil || len(traces) != 1 {
		t.Fatalf("traces %v %v", traces, err)
	}
	one, _, err := db.Trace(t.Context(), traces[0].ID)
	if err != nil || one.Spans[0].Attributes[0].Value != strings.Repeat("é", 1000) {
		t.Errorf("the value was not cut: %v", err)
	}
}
