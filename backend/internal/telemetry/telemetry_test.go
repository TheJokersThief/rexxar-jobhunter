package telemetry_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

func clearEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_SDK_DISABLED",
	} {
		t.Setenv(name, "")
	}
}

func TestSetupWithoutADestinationChangesNothing(t *testing.T) {
	clearEnvironment(t)
	tel := telemetry.Setup(t.Context(), telemetry.Config{Version: "test"})
	defer tel.Shutdown(t.Context())

	next := slog.NewTextHandler(io.Discard, nil)
	if tel.LogHandler(next) != slog.Handler(next) {
		t.Error("the log handler changed")
	}
	_, span := otel.Tracer("test").Start(t.Context(), "x")
	if span.IsRecording() {
		t.Error("a span records")
	}
}

func TestSetupSendsToTheEndpointOfTheEnvironment(t *testing.T) {
	clearEnvironment(t)
	var paths atomic.Value
	paths.Store("")
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		paths.Store(paths.Load().(string) + r.URL.Path + " ")
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)

	tel := telemetry.Setup(t.Context(), telemetry.Config{Version: "test"})
	log := slog.New(tel.LogHandler(slog.NewTextHandler(io.Discard, nil)))
	ctx, span := otel.Tracer("test").Start(t.Context(), "x")
	log.InfoContext(ctx, "hello")
	span.End()
	tel.Shutdown(t.Context())

	for _, path := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		if !strings.Contains(paths.Load().(string), path) {
			t.Errorf("nothing sent to %s: %q", path, paths.Load())
		}
	}
}

func TestShutdownGivesUpOnACollectorThatDoesNotAnswer(t *testing.T) {
	clearEnvironment(t)
	release := make(chan struct{})
	collector := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer collector.Close()
	defer close(release)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)

	tel := telemetry.Setup(t.Context(), telemetry.Config{Version: "test"})
	_, span := otel.Tracer("test").Start(t.Context(), "x")
	started := time.Now()
	span.End()
	if time.Since(started) > time.Second {
		t.Error("the end of a span waits for the collector")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	tel.Shutdown(ctx)
	if time.Since(started) > 5*time.Second {
		t.Error("shutdown did not stop at its deadline")
	}
}
