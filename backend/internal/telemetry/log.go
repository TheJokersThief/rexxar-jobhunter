package telemetry

import (
	"context"
	"log/slog"
	"runtime"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/trace"
)

// The attributes that an exported log record can have. Any other one can hold a
// secret or a text of the user, so it stays on stdout.
var exported = []string{
	"addr", "clusters", "company_id", "count", "file", "job_id", "jobs", "kind", "model", "retry_in",
	"seconds", "signal", "slug", "version",
}

// LogHandler adds the trace and span ids to what next writes, and exports the
// records when a log destination is set. Without any signal it returns next.
func (t *Telemetry) LogHandler(next slog.Handler) slog.Handler {
	if len(t.shutdown) == 0 {
		return next
	}
	h := &logHandler{next: next}
	if t.logs != nil {
		h.logger = t.logs.Logger(Scope)
	}
	return h
}

type logHandler struct {
	next   slog.Handler
	logger log.Logger
	attrs  []attribute.KeyValue
}

func (h *logHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *logHandler) Handle(ctx context.Context, r slog.Record) error {
	if h.logger != nil {
		h.export(ctx, r)
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r = r.Clone()
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.next.Handle(ctx, r)
}

func (h *logHandler) export(ctx context.Context, r slog.Record) {
	var out log.Record
	out.SetTimestamp(r.Time)
	// The text of a message of a library is free text. Ours are constants.
	body := "a library logged a message, which is not exported"
	if ours(r.PC) {
		body = r.Message
	}
	out.SetBody(attribute.StringValue(body))
	// slog levels are 4 apart from Debug at -4, which is severity 5.
	out.SetSeverity(log.Severity(r.Level + 9))
	out.SetSeverityText(r.Level.String())
	out.AddAttributes(h.attrs...)
	r.Attrs(func(a slog.Attr) bool {
		if kv, ok := safe(a); ok {
			out.AddAttributes(kv)
		}
		return true
	})
	h.logger.Emit(ctx, out)
}

// ours reports whether the application made the call.
func ours(pc uintptr) bool {
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	return strings.HasPrefix(frame.Function, Scope+"/") || strings.HasPrefix(frame.Function, "main.")
}

func safe(a slog.Attr) (attribute.KeyValue, bool) {
	value := a.Value.Resolve()
	if a.Key == "error" || a.Key == "err" {
		if err, ok := value.Any().(error); ok {
			return attribute.String("error.type", ErrorType(err)), true
		}
		return attribute.KeyValue{}, false
	}
	if !slices.Contains(exported, a.Key) {
		return attribute.KeyValue{}, false
	}
	if value.Kind() == slog.KindInt64 {
		return attribute.Int64(a.Key, value.Int64()), true
	}
	return attribute.String(a.Key, value.String()), true
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := *h
	out.next = h.next.WithAttrs(attrs)
	out.attrs = slices.Clone(h.attrs)
	for _, a := range attrs {
		if kv, ok := safe(a); ok {
			out.attrs = append(out.attrs, kv)
		}
	}
	return &out
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	out := *h
	out.next = h.next.WithGroup(name)
	return &out
}
