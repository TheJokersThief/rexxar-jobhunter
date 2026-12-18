package telemetry_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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
	// The signals shut down at the same time, so their requests can overlap.
	var mu sync.Mutex
	var paths string
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		paths += r.URL.Path + " "
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)

	tel := telemetry.Setup(t.Context(), telemetry.Config{Version: "test"})
	log := slog.New(tel.LogHandler(slog.NewTextHandler(io.Discard, nil)))
	ctx, span := otel.Tracer("test").Start(t.Context(), "x")
	log.InfoContext(ctx, "hello")
	span.End()
	tel.Shutdown(t.Context())

	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		if !strings.Contains(paths, path) {
			t.Errorf("nothing sent to %s: %q", path, paths)
		}
	}
}

// A collector can repeat the request headers, which hold a key, in its answer.
func TestExportFailureDoesNotPrintTheHeaders(t *testing.T) {
	clearEnvironment(t)
	const key = "CANARY-HEADER"
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, r.Header.Get("Authorization"), http.StatusBadRequest)
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "authorization="+key+",%zz="+key)

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = write, write
	defer func() { os.Stdout, os.Stderr = stdout, stderr }()

	tel := telemetry.Setup(t.Context(), telemetry.Config{Version: "test"})
	_, span := otel.Tracer("test").Start(t.Context(), "x")
	span.End()
	tel.Shutdown(t.Context())
	os.Stdout, os.Stderr = stdout, stderr
	_ = write.Close()

	printed, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(printed), "export failed") {
		t.Errorf("no warning: %s", printed)
	}
	if strings.Contains(string(printed), key) {
		t.Errorf("the key is printed: %s", printed)
	}
}

func TestShutdownGivesUpOnACollectorThatDoesNotAnswer(t *testing.T) {
	for _, protocol := range []string{"http/protobuf", "grpc"} {
		t.Run(protocol, func(t *testing.T) { shutdownWithASilentCollector(t, protocol) })
	}
}

func shutdownWithASilentCollector(t *testing.T, protocol string) {
	t.Helper()
	clearEnvironment(t)
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", protocol)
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
