// Package telemetryapi serves TelemetryService, which reads the telemetry that
// the server keeps for its own view.
package telemetryapi

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	telemetryv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/telemetry/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/telemetry/v1/telemetryv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

const (
	maxHours = 72
	// The number of intervals of a chart.
	intervals = 60
	pageSize  = 50
)

// Handler returns the route prefix and HTTP handler for TelemetryService.
func Handler(db *store.TelemetryDB, now func() time.Time) (string, http.Handler) {
	return telemetryv1connect.NewTelemetryServiceHandler(&service{db: db, now: now}, api.Options())
}

type service struct {
	db  *store.TelemetryDB
	now func() time.Time
}

func (s *service) since(hours int32) (time.Time, time.Duration, error) {
	if hours < 1 || hours > maxHours {
		return time.Time{}, 0, api.Invalid("hours is from 1 to " + strconv.Itoa(maxHours))
	}
	length := time.Duration(hours) * time.Hour
	return s.now().Add(-length), length, nil
}

func summary(t telemetry.TraceSummary) *telemetryv1.TraceSummary {
	return &telemetryv1.TraceSummary{
		TraceId: t.ID, StartTime: timestamppb.New(t.Start), Duration: durationpb.New(t.Duration),
		Operation: t.Operation, Error: t.Error, Slow: t.Slow,
	}
}

func (s *service) ListTraces(
	ctx context.Context, req *connect.Request[telemetryv1.ListTracesRequest],
) (*connect.Response[telemetryv1.ListTracesResponse], error) {
	since, _, err := s.since(req.Msg.GetHours())
	if err != nil {
		return nil, err
	}
	// The token is the number of traces before the page.
	offset, err := api.ParsePageToken(req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	// One more trace than the page shows whether a next page exists.
	traces, err := s.db.Traces(ctx, telemetry.TraceFilter{
		Since: since, ErrorsOnly: req.Msg.GetErrorsOnly(), SlowOnly: req.Msg.GetSlowOnly(),
		Operation: req.Msg.GetOperation(), Limit: pageSize + 1, Offset: int(offset),
	})
	if err != nil {
		return nil, api.Internal(ctx, "list traces", err)
	}
	res := &telemetryv1.ListTracesResponse{}
	if res.Operations, err = s.db.Operations(ctx, since); err != nil {
		return nil, api.Internal(ctx, "list operations", err)
	}
	if len(traces) > pageSize {
		traces = traces[:pageSize]
		res.NextPageToken = api.PageToken(offset + pageSize)
	}
	for _, t := range traces {
		res.Traces = append(res.Traces, summary(t))
	}
	return connect.NewResponse(res), nil
}

func attributes(in []telemetry.Attribute) []*telemetryv1.Attribute {
	out := make([]*telemetryv1.Attribute, len(in))
	for i, a := range in {
		out[i] = &telemetryv1.Attribute{Key: a.Key, Value: a.Value}
	}
	return out
}

func (s *service) GetTrace(
	ctx context.Context, req *connect.Request[telemetryv1.GetTraceRequest],
) (*connect.Response[telemetryv1.GetTraceResponse], error) {
	trace, found, err := s.db.Trace(ctx, req.Msg.GetTraceId())
	if err != nil {
		return nil, api.Internal(ctx, "get trace", err)
	}
	if !found {
		return nil, api.NotFound("the server does not have this trace")
	}
	res := &telemetryv1.GetTraceResponse{Trace: summary(trace.Trace)}
	for _, span := range trace.Spans {
		res.Spans = append(res.Spans, &telemetryv1.Span{
			SpanId: span.ID, ParentSpanId: span.ParentID, Name: span.Name,
			Offset: durationpb.New(span.Start.Sub(trace.Trace.Start)), Duration: durationpb.New(span.Duration),
			Error: span.Error, Attributes: attributes(span.Attributes), LinkedTraceIds: span.Links,
		})
	}
	for _, l := range trace.Logs {
		res.Logs = append(res.Logs, &telemetryv1.LogRecord{
			SpanId: l.SpanID, Time: timestamppb.New(l.Time), Severity: l.Severity, Body: l.Body,
			Attributes: attributes(l.Attributes),
		})
	}
	return connect.NewResponse(res), nil
}

func (s *service) GetHealth(
	ctx context.Context, req *connect.Request[telemetryv1.GetHealthRequest],
) (*connect.Response[telemetryv1.GetHealthResponse], error) {
	since, length, err := s.since(req.Msg.GetHours())
	if err != nil {
		return nil, err
	}
	points, err := s.db.Points(ctx, since)
	if err != nil {
		return nil, api.Internal(ctx, "health", err)
	}
	step := length / intervals
	res := &telemetryv1.GetHealthResponse{}
	times := make([]*timestamppb.Timestamp, intervals)
	for i := range times {
		times[i] = timestamppb.New(since.Add(time.Duration(i) * step))
	}
	res.Times = times
	for _, c := range charts(points, since, step) {
		series := &telemetryv1.Series{Chart: c.chart, Name: c.name}
		for i := range intervals {
			if v, ok := c.values[i].value(c.kind); ok {
				series.Points = append(series.Points, &telemetryv1.Point{Time: times[i], Value: v})
			}
		}
		res.Series = append(res.Series, series)
	}
	return connect.NewResponse(res), nil
}

// How the points of one interval become one value.
type kind int

const (
	counted   kind = iota // The number of events.
	totalled              // The sum of the events.
	average               // The mean of an event.
	latest                // A gauge: the highest value of the interval.
	median                // Of a histogram, in milliseconds.
	nineFive              // The 95th percentile, in milliseconds.
	megabytes             // A gauge of bytes.
)

type cell struct {
	seen    bool
	count   uint64
	sum     float64
	high    float64
	bounds  []float64
	buckets []uint64
}

func (c *cell) add(p telemetry.MetricPoint) {
	c.seen = true
	c.count += p.Count
	c.sum += p.Sum
	c.high = max(c.high, p.Sum)
	if c.buckets == nil {
		c.bounds, c.buckets = p.Bounds, slices.Clone(p.Buckets)
	} else if len(c.buckets) == len(p.Buckets) {
		for i, n := range p.Buckets {
			c.buckets[i] += n
		}
	}
}

// value is false when the interval has no value. An interval without events
// counts as none.
func (c *cell) value(k kind) (float64, bool) {
	switch k {
	case counted:
		return float64(c.count), true
	case totalled:
		return c.sum, true
	case average:
		return c.sum / float64(c.count), c.count > 0
	case latest:
		return c.high, c.seen
	case megabytes:
		return c.high / (1 << 20), c.seen
	case median:
		return c.quantile(0.5)
	case nineFive:
		return c.quantile(0.95)
	}
	return 0, false
}

// quantile reads a percentile from the buckets, on a straight line between the
// bounds of its bucket.
func (c *cell) quantile(q float64) (float64, bool) {
	if c.count == 0 || len(c.bounds) == 0 || len(c.buckets) != len(c.bounds)+1 {
		return 0, false
	}
	rank := q * float64(c.count)
	var seen float64
	low := 0.0
	for i, bound := range c.bounds {
		n := float64(c.buckets[i])
		if n > 0 && seen+n >= rank {
			return 1000 * (low + (bound-low)*(rank-seen)/n), true
		}
		seen, low = seen+n, bound
	}
	// Above the last bound there is no upper end.
	return 1000 * low, true
}

type line struct {
	chart, name string
	kind        kind
	values      []cell
}

// charts puts the points in the lines of the charts.
func charts(points []telemetry.MetricPoint, since time.Time, step time.Duration) []*line {
	var lines []*line
	add := func(chart, name string, k kind, at int, p telemetry.MetricPoint) {
		i := slices.IndexFunc(lines, func(l *line) bool { return l.chart == chart && l.name == name })
		if i < 0 {
			i, lines = len(lines), append(lines, &line{chart: chart, name: name, kind: k, values: make([]cell, intervals)})
		}
		lines[i].values[at].add(p)
	}
	for _, p := range points {
		at := min(int(p.Time.Sub(since)/step), intervals-1)
		if at < 0 {
			continue
		}
		switch p.Name {
		case "rpc.server.call.duration", "mcp.server.operation.duration":
			// The two add up to all requests, so a chart can stack them.
			succeeded, failed := p, p
			if p.Failed {
				succeeded.Count = 0
			} else {
				failed.Count = 0
			}
			add("requests", "Succeeded", counted, at, succeeded)
			add("requests", "Errors", counted, at, failed)
			add("latency", "p50", median, at, p)
			add("latency", "p95", nineFive, at, p)
		case "rexxar.poll.duration":
			add("polls", p.Label, counted, at, p)
		case "gen_ai.client.operation.duration":
			add("llmTime", p.Label, average, at, p)
		case "gen_ai.client.token.usage":
			add("tokens", p.Label, totalled, at, p)
		case "rexxar.queue.depth":
			add("queueDepth", p.Label, latest, at, p)
		case "rexxar.queue.oldest_age":
			add("queueAge", p.Label, latest, at, p)
		case "go.goroutine.count":
			add("goroutines", "Goroutines", latest, at, p)
		case "go.memory.used":
			add("memory", "Memory", megabytes, at, p)
		}
	}
	slices.SortFunc(lines, func(a, b *line) int {
		return cmp.Or(strings.Compare(a.chart, b.chart), strings.Compare(a.name, b.name))
	})
	return lines
}
