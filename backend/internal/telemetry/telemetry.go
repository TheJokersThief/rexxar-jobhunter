// Package telemetry sets up OpenTelemetry and holds what the instrumented
// packages share. It is the only package that creates providers and exporters.
// The others use the global API of OpenTelemetry, which does nothing until Setup
// installs providers.
//
// Nothing that comes from a user, a job board or a model goes into a signal: no
// error text, only the type of an error.
package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	lognoop "go.opentelemetry.io/otel/log/noop"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/go-logr/logr"
)

const serviceName = "rexxar"

// Config says what Setup adds to the OTLP exporters, which come from the
// standard OTEL_ environment variables. A new local sink goes in these lists.
type Config struct {
	Version       string
	SpanExporters []sdktrace.SpanExporter
	MetricReaders []sdkmetric.Reader
	LogExporters  []sdklog.Exporter
	// Local, when set, also keeps telemetry in this database. The caller closes
	// it after Shutdown.
	Local LocalStore
}

// Telemetry is the running setup.
type Telemetry struct {
	logs     *sdklog.LoggerProvider
	local    *writer
	shutdown []func(context.Context) error
}

// Setup installs the providers of the signals that have a destination. It never
// fails: a destination that cannot be set up is left out with a warning.
func Setup(ctx context.Context, c Config) *Telemetry {
	t := &Telemetry{}
	if strings.EqualFold(os.Getenv("OTEL_SDK_DISABLED"), "true") {
		return t
	}
	// The internal logger of OpenTelemetry prints the value of a variable that
	// it cannot read, which can be a header with a key.
	otel.SetLogger(logr.Discard())
	otel.SetErrorHandler(&errorHandler{log: slog.New(slog.NewJSONHandler(os.Stdout, nil))})

	if wants("TRACES") {
		exporter, err := pick("TRACES",
			func() (sdktrace.SpanExporter, error) { return otlptracehttp.New(ctx) },
			func() (sdktrace.SpanExporter, error) { return otlptracegrpc.New(ctx) })
		if err == nil {
			c.SpanExporters = append(c.SpanExporters, exporter)
		} else {
			warnSetup("traces")
		}
	}
	if wants("METRICS") {
		exporter, err := pick("METRICS",
			func() (sdkmetric.Exporter, error) { return otlpmetrichttp.New(ctx) },
			func() (sdkmetric.Exporter, error) { return otlpmetricgrpc.New(ctx) })
		if err == nil {
			c.MetricReaders = append(c.MetricReaders, sdkmetric.NewPeriodicReader(exporter))
		} else {
			warnSetup("metrics")
		}
	}
	if wants("LOGS") {
		exporter, err := pick("LOGS",
			func() (sdklog.Exporter, error) { return otlploghttp.New(ctx) },
			func() (sdklog.Exporter, error) { return otlploggrpc.New(ctx) })
		if err == nil {
			c.LogExporters = append(c.LogExporters, exporter)
		} else {
			warnSetup("logs")
		}
	}

	// The attributes of the environment come last, so they win.
	res, err := resource.New(ctx,
		resource.WithAttributes(attrString("service.name", serviceName), attrString("service.version", c.Version)),
		resource.WithTelemetrySDK(), resource.WithFromEnv())
	if err != nil {
		slog.Warn("telemetry: some resource attributes are not valid")
	}

	if c.Local != nil {
		t.local = newWriter(c.Local)
		c.MetricReaders = append(c.MetricReaders, sdkmetric.NewPeriodicReader(localMetrics{t.local}))
	}

	if len(c.SpanExporters) > 0 || t.local != nil {
		options := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
		for _, e := range c.SpanExporters {
			options = append(options, sdktrace.WithBatcher(scrubbed{e}))
		}
		if t.local != nil {
			options = append(options, sdktrace.WithSampler(recordAll{envSampler()}),
				sdktrace.WithSpanProcessor(&localSpans{w: t.local, pending: map[trace.TraceID][]SpanRecord{}}))
		}
		provider := sdktrace.NewTracerProvider(options...)
		otel.SetTracerProvider(provider)
		// Incoming requests only: no outgoing request gets trace headers.
		otel.SetTextMapPropagator(propagation.TraceContext{})
		t.shutdown = append(t.shutdown, provider.Shutdown)
	}
	if len(c.MetricReaders) > 0 {
		options := []sdkmetric.Option{sdkmetric.WithResource(res)}
		for _, r := range c.MetricReaders {
			options = append(options, sdkmetric.WithReader(r))
		}
		provider := sdkmetric.NewMeterProvider(options...)
		otel.SetMeterProvider(provider)
		if err := runtime.Start(runtime.WithMeterProvider(provider)); err != nil {
			slog.Warn("telemetry: no runtime metrics")
		}
		t.shutdown = append(t.shutdown, provider.Shutdown)
	}
	if len(c.LogExporters) > 0 || t.local != nil {
		options := []sdklog.LoggerProviderOption{sdklog.WithResource(res)}
		for _, e := range c.LogExporters {
			options = append(options, sdklog.WithProcessor(sdklog.NewBatchProcessor(e)))
		}
		if t.local != nil {
			// The export only puts the record in a queue, so it can be direct.
			options = append(options, sdklog.WithProcessor(sdklog.NewSimpleProcessor(localLogs{t.local})))
		}
		t.logs = sdklog.NewLoggerProvider(options...)
		otel.SetLoggerProvider(t.logs)
		t.shutdown = append(t.shutdown, t.logs.Shutdown)
	}
	if len(t.shutdown) == 0 {
		slog.Warn("telemetry is on, but it has no destination: set OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	return t
}

// KeepsLocal reports whether telemetry goes to the local store.
func (t *Telemetry) KeepsLocal() bool { return t.local != nil }

// Shutdown sends what is waiting, until ctx ends, and turns the signals off.
func (t *Telemetry) Shutdown(ctx context.Context) {
	if len(t.shutdown) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, shutdown := range t.shutdown {
		wg.Go(func() {
			if err := shutdown(ctx); err != nil {
				otel.Handle(err)
			}
		})
	}
	wg.Wait()
	if t.local != nil {
		t.local.close(ctx)
		t.local = nil
	}
	otel.SetTracerProvider(tracenoop.NewTracerProvider())
	otel.SetMeterProvider(metricnoop.NewMeterProvider())
	otel.SetLoggerProvider(lognoop.NewLoggerProvider())
	t.shutdown = nil
}

// wants reports whether the environment names an OTLP destination for a signal.
func wants(signal string) bool {
	switch os.Getenv("OTEL_" + signal + "_EXPORTER") {
	case "", "otlp":
	default:
		return false
	}
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" || os.Getenv("OTEL_EXPORTER_OTLP_"+signal+"_ENDPOINT") != ""
}

func pick[T any](signal string, overHTTP, overGRPC func() (T, error)) (T, error) {
	protocol := os.Getenv("OTEL_EXPORTER_OTLP_" + signal + "_PROTOCOL")
	if protocol == "" {
		protocol = os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL")
	}
	switch protocol {
	case "grpc":
		return overGRPC()
	case "", "http/protobuf":
		return overHTTP()
	}
	var none T
	return none, errors.New("unknown protocol")
}

func warnSetup(signal string) {
	slog.Warn("telemetry: the exporter cannot be set up, check the OTEL_EXPORTER_OTLP_ variables", "signal", signal)
}

// errorHandler reports export failures on stdout only, at most once a minute.
// The text of an error can hold what a collector answers, which can repeat the
// request headers, so only its type is shown.
type errorHandler struct {
	log  *slog.Logger
	mu   sync.Mutex
	next time.Time
}

func (h *errorHandler) Handle(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Now().Before(h.next) {
		return
	}
	h.next = time.Now().Add(time.Minute)
	h.log.Warn("telemetry: export failed, check the collector and the OTEL_EXPORTER_OTLP_ variables",
		"error_type", ErrorType(err))
}
