package telemetry

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Handler traces and measures the incoming requests.
func Handler(next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, "http",
		// A fixed name keeps the Host header out of the metrics.
		otelhttp.WithServerName(serviceName),
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			return method(r.Method) + " " + route(r.URL.Path)
		}))
}

// route names a group of paths. The client chooses the path, so the name does
// not repeat it.
func route(path string) string {
	switch {
	case strings.HasPrefix(path, "/rexxar."):
		return "/rexxar.*"
	case path == "/mcp":
		return "/mcp"
	}
	return "/"
}

func method(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions, http.MethodPatch:
		return m
	}
	return "_OTHER"
}

type boardKey struct{}

type board struct{ kind, slug, host string }

// WithBoard marks the requests of ctx as requests for one job board. host is the
// service of the board system, which stands for its hosts in the metrics.
func WithBoard(ctx context.Context, kind, slug, host string) context.Context {
	return context.WithValue(ctx, boardKey{}, board{kind, slug, host})
}

// Transport traces and measures outgoing requests. It records no path and no
// query, and it adds no header: the other side is a third party. A nil next is
// http.DefaultTransport.
func Transport(next http.RoundTripper) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	return transport{next}
}

type transport struct{ next http.RoundTripper }

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) {
	attrs := []attribute.KeyValue{attrString("http.request.method", method(r.Method))}
	host := r.URL.Hostname()
	var spanOnly []attribute.KeyValue
	if b, ok := r.Context().Value(boardKey{}).(board); ok {
		attrs = append(attrs, attrString("rexxar.ats", b.kind))
		spanOnly = append(spanOnly, attrString("rexxar.company.slug", b.slug), attrString("server.address", host))
		host = b.host
	}
	attrs = append(attrs, attrString("server.address", host))
	// The span attributes come last, so the exact host wins on the span.
	ctx, span := otel.Tracer(Scope).Start(r.Context(), method(r.Method),
		trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...), trace.WithAttributes(spanOnly...))
	defer span.End()
	started := time.Now()
	res, err := t.next.RoundTrip(r.WithContext(ctx))
	failure := ""
	switch {
	case err != nil:
		failure = ErrorType(err)
	default:
		status := attribute.Int("http.response.status_code", res.StatusCode)
		attrs = append(attrs, status)
		span.SetAttributes(status)
		if res.StatusCode >= http.StatusBadRequest {
			failure = strconv.Itoa(res.StatusCode)
		}
	}
	if failure != "" {
		span.SetStatus(codes.Error, "")
		span.SetAttributes(attrString("error.type", failure))
		attrs = append(attrs, attrString("error.type", failure))
	}
	Seconds(ctx, "http.client.request.duration", time.Since(started), attrs...)
	return res, err
}
