package telemetry

// The local sinks keep traces, some metrics and the logs of traces in the
// telemetry database, for the view in the application. Everything that reaches
// them is scrubbed as an export is, and nothing here waits for the database.

import (
	"context"
	"encoding/hex"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// SlowTrace is the duration from which a trace is slow.
const SlowTrace = time.Second

const (
	queueSize     = 2048
	writeSize     = 500
	writeEvery    = time.Second
	pruneEvery    = 10 * time.Minute
	pendingTraces = 1000
	traceSpans    = 1000
	// The longest value of an attribute or of a log message that is kept. A
	// client chooses some of them, such as the path of a request.
	valueRunes = 1000
)

// The calls that the screens repeat on their own. A trace of one of them is
// kept only when it failed or was slow.
var routine = []string{
	"rexxar.company.v1.CompanyService/ListCompanies",
	"rexxar.job.v1.JobService/ListClusters",
	"rexxar.pipeline.v1.PipelineService/GetPipelineStatus",
	"rexxar.pipeline.v1.PipelineService/ListDeadWorkItems",
	"rexxar.system.v1.SystemService/GetStatus",
}

func isRoutine(rpc string) bool {
	return strings.HasPrefix(rpc, "rexxar.telemetry.") || slices.Contains(routine, rpc)
}

// writer moves records to the database in one goroutine. Its queue is bounded,
// and what does not fit is dropped.
type writer struct {
	db    LocalStore
	queue chan Batch
	stop  chan struct{}
	done  chan struct{}
	log   *slog.Logger
	next  time.Time // The earliest time of the next warning.
}

func newWriter(db LocalStore) *writer {
	w := &writer{
		db: db, queue: make(chan Batch, queueSize), stop: make(chan struct{}), done: make(chan struct{}),
		// Not the default logger, whose records come back here.
		log: slog.New(slog.NewJSONHandler(os.Stdout, nil)),
	}
	go w.run()
	return w
}

func (w *writer) add(b Batch) {
	select {
	case w.queue <- b:
	default:
	}
}

func (w *writer) run() {
	defer close(w.done)
	write := time.NewTicker(writeEvery)
	defer write.Stop()
	prune := time.NewTicker(pruneEvery)
	defer prune.Stop()
	var batch Batch
	size := 0
	flush := func() {
		if size > 0 {
			w.report(w.db.Write(context.Background(), batch))
			batch, size = Batch{}, 0
		}
	}
	take := func(b Batch) {
		batch.Traces = append(batch.Traces, b.Traces...)
		batch.Logs = append(batch.Logs, b.Logs...)
		batch.Points = append(batch.Points, b.Points...)
		if size++; size >= writeSize {
			flush()
		}
	}
	w.report(w.db.Prune(context.Background(), time.Now()))
	for {
		select {
		case b := <-w.queue:
			take(b)
		case <-write.C:
			flush()
		case <-prune.C:
			w.report(w.db.Prune(context.Background(), time.Now()))
		case <-w.stop:
			for {
				select {
				case b := <-w.queue:
					take(b)
				default:
					flush()
					return
				}
			}
		}
	}
}

// report warns at most once a minute. The error is of SQLite or of a file, so it
// holds no data of the user.
func (w *writer) report(err error) {
	if err == nil || time.Now().Before(w.next) {
		return
	}
	w.next = time.Now().Add(time.Minute)
	w.log.Warn("telemetry: the local store failed, some telemetry is lost", "error", err)
}

// close writes what waits, until ctx ends.
func (w *writer) close(ctx context.Context) {
	close(w.stop)
	select {
	case <-w.done:
	case <-ctx.Done():
	}
}

// recordAll records the spans that the sampler of the export drops, so that the
// local store has every trace. The export still sends only sampled spans.
type recordAll struct{ sdktrace.Sampler }

func (r recordAll) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	result := r.Sampler.ShouldSample(p)
	if result.Decision == sdktrace.Drop {
		result.Decision = sdktrace.RecordOnly
	}
	return result
}

// envSampler is the sampler of the OTEL_TRACES_SAMPLER variables. The SDK reads
// them itself, but gives no access to the result.
func envSampler() sdktrace.Sampler {
	ratio, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv("OTEL_TRACES_SAMPLER_ARG")), 64)
	if err != nil || ratio < 0 || ratio > 1 {
		ratio = 1
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("OTEL_TRACES_SAMPLER"))) {
	case "always_on":
		return sdktrace.AlwaysSample()
	case "always_off":
		return sdktrace.NeverSample()
	case "traceidratio":
		return sdktrace.TraceIDRatioBased(ratio)
	case "parentbased_always_off":
		return sdktrace.ParentBased(sdktrace.NeverSample())
	case "parentbased_traceidratio":
		return sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))
	}
	return sdktrace.ParentBased(sdktrace.AlwaysSample())
}

// localSpans collects the spans of a trace until its first span ends, and then
// decides whether to keep the trace.
type localSpans struct {
	w       *writer
	mu      sync.Mutex
	pending map[trace.TraceID][]SpanRecord
}

func (l *localSpans) OnStart(context.Context, sdktrace.ReadWriteSpan) {}
func (l *localSpans) Shutdown(context.Context) error                  { return nil }
func (l *localSpans) ForceFlush(context.Context) error                { return nil }

func (l *localSpans) OnEnd(s sdktrace.ReadOnlySpan) {
	span := record(scrubbedSpan{s})
	id := s.SpanContext().TraceID()
	first := !s.Parent().IsValid() || s.Parent().IsRemote()

	l.mu.Lock()
	defer l.mu.Unlock()
	spans, known := l.pending[id]
	if !first {
		if !known && len(l.pending) >= pendingTraces {
			// A trace whose first span never ends must not stay for ever.
			for old := range l.pending {
				delete(l.pending, old)
				break
			}
		}
		// Failed spans have more room, but not without end.
		if len(spans) < traceSpans || (span.Error && len(spans) < 2*traceSpans) {
			l.pending[id] = append(spans, span)
		}
		return
	}
	delete(l.pending, id)
	if t, keep := finish(id, span, append(spans, span)); keep {
		l.w.add(Batch{Traces: []TraceRecord{t}})
	}
}

func finish(id trace.TraceID, first SpanRecord, spans []SpanRecord) (TraceRecord, bool) {
	summary := TraceSummary{
		ID: id.String(), Start: first.Start, Duration: first.Duration, Operation: first.Name,
		Slow: first.Duration >= SlowTrace,
	}
	summary.Error = slices.ContainsFunc(spans, func(s SpanRecord) bool { return s.Error })
	// The first span of a request has only the group of its path. The call or
	// the tool below it says what was done.
	// A load of the files of the app is routine too.
	boring := first.Name == "GET /" || first.Name == "HEAD /"
	if strings.HasSuffix(first.Name, " /rexxar.*") || strings.HasSuffix(first.Name, " /mcp") {
		for _, s := range spans {
			if s.ParentID == first.ID && (strings.HasPrefix(s.Name, "rexxar.") || strings.HasPrefix(s.Name, "tools/")) {
				summary.Operation, boring = s.Name, isRoutine(s.Name)
				break
			}
		}
	}
	return TraceRecord{Trace: summary, Spans: spans}, !boring || summary.Error || summary.Slow
}

func record(s sdktrace.ReadOnlySpan) SpanRecord {
	out := SpanRecord{
		ID: s.SpanContext().SpanID().String(), Name: s.Name(), Start: s.StartTime(),
		Duration: s.EndTime().Sub(s.StartTime()), Error: s.Status().Code == codes.Error,
	}
	if parent := s.Parent(); parent.IsValid() {
		id := parent.SpanID()
		out.ParentID = hex.EncodeToString(id[:])
	}
	add := func(attrs []attribute.KeyValue) {
		for _, a := range attrs {
			out.Attributes = append(out.Attributes, Attribute{Key: string(a.Key), Value: short(a.Value.String())})
		}
	}
	add(s.Attributes())
	for _, e := range s.Events() {
		add(e.Attributes)
	}
	for _, link := range s.Links() {
		out.Links = append(out.Links, link.SpanContext.TraceID().String())
	}
	return out
}

// short cuts a value after valueRunes characters.
func short(s string) string {
	n := 0
	for i := range s {
		if n == valueRunes {
			return s[:i]
		}
		n++
	}
	return s
}

// localLogs keeps the records of traced operations. They are scrubbed by the
// log handler, as the exported ones are.
type localLogs struct{ w *writer }

func (l localLogs) Shutdown(context.Context) error   { return nil }
func (l localLogs) ForceFlush(context.Context) error { return nil }

func (l localLogs) Export(_ context.Context, records []sdklog.Record) error {
	for _, r := range records {
		if !r.TraceID().IsValid() {
			continue
		}
		out := LogRecord{
			TraceID: r.TraceID().String(), SpanID: r.SpanID().String(), Time: r.Timestamp(),
			Severity: r.SeverityText(), Body: short(r.Body().String()),
		}
		r.WalkAttributes(func(a attribute.KeyValue) bool {
			out.Attributes = append(out.Attributes, Attribute{Key: string(a.Key), Value: short(a.Value.String())})
			return true
		})
		l.w.add(Batch{Logs: []LogRecord{out}})
	}
	return nil
}

// The metrics of the health charts, and the attribute that names a series. The
// other metrics and attributes are not kept.
var charted = map[string]attribute.Key{ //nolint:gosec // Names of metrics, not credentials.
	"rpc.server.call.duration":         "rpc.method",
	"mcp.server.operation.duration":    "gen_ai.tool.name",
	"rexxar.poll.duration":             "rexxar.ats",
	"gen_ai.client.operation.duration": "gen_ai.operation.name",
	"gen_ai.client.token.usage":        "gen_ai.token.type",
	"rexxar.queue.depth":               "messaging.destination.name",
	"rexxar.queue.oldest_age":          "messaging.destination.name",
	"go.goroutine.count":               "",
	"go.memory.used":                   "",
}

type localMetrics struct{ w *writer }

func (l localMetrics) Shutdown(context.Context) error   { return nil }
func (l localMetrics) ForceFlush(context.Context) error { return nil }

// Temporality gives each interval its own counts, so that the points can be
// added up. A value that goes up and down is the value at the end.
func (l localMetrics) Temporality(kind sdkmetric.InstrumentKind) metricdata.Temporality {
	switch kind {
	case sdkmetric.InstrumentKindCounter, sdkmetric.InstrumentKindHistogram, sdkmetric.InstrumentKindObservableCounter:
		return metricdata.DeltaTemporality
	}
	return metricdata.CumulativeTemporality
}

func (l localMetrics) Aggregation(kind sdkmetric.InstrumentKind) sdkmetric.Aggregation {
	return sdkmetric.DefaultAggregationSelector(kind)
}

type series struct {
	name, label string
	failed      bool
}

type points map[series]*MetricPoint

func (l localMetrics) Export(_ context.Context, data *metricdata.ResourceMetrics) error {
	out := points{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			key, ok := charted[m.Name]
			if !ok {
				continue
			}
			switch d := m.Data.(type) {
			case metricdata.Histogram[float64]:
				addHistogram(out, m.Name, key, d)
			case metricdata.Histogram[int64]:
				addHistogram(out, m.Name, key, d)
			case metricdata.Gauge[int64]:
				addValues(out, m.Name, key, d.DataPoints)
			case metricdata.Gauge[float64]:
				addValues(out, m.Name, key, d.DataPoints)
			case metricdata.Sum[int64]:
				addValues(out, m.Name, key, d.DataPoints)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	var batch Batch
	for _, p := range out {
		batch.Points = append(batch.Points, *p)
	}
	l.w.add(batch)
	return nil
}

// at returns the point of a data point. It is nil for a call that a screen
// repeats on its own and that did not fail.
func (p points) at(name string, key attribute.Key, attrs attribute.Set, t time.Time) *MetricPoint {
	label := ""
	if value, ok := attrs.Value(key); ok {
		label = value.String()
	}
	_, failed := attrs.Value("error.type")
	if name == "rpc.server.call.duration" && isRoutine(label) && !failed {
		return nil
	}
	s := series{name, label, failed}
	if p[s] == nil {
		p[s] = &MetricPoint{Time: t, Name: name, Label: label, Failed: failed}
	}
	return p[s]
}

func addValues[N int64 | float64](out points, name string, key attribute.Key, data []metricdata.DataPoint[N]) {
	for _, d := range data {
		if p := out.at(name, key, d.Attributes, d.Time); p != nil {
			p.Sum += float64(d.Value)
		}
	}
}

func addHistogram[N int64 | float64](out points, name string, key attribute.Key, data metricdata.Histogram[N]) {
	for _, d := range data.DataPoints {
		p := out.at(name, key, d.Attributes, d.Time)
		if p == nil || d.Count == 0 {
			continue
		}
		p.Count += d.Count
		p.Sum += float64(d.Sum)
		if p.Buckets == nil {
			p.Bounds, p.Buckets = slices.Clone(d.Bounds), slices.Clone(d.BucketCounts)
		} else if len(p.Buckets) == len(d.BucketCounts) {
			for i, n := range d.BucketCounts {
				p.Buckets[i] += n
			}
		}
	}
}
