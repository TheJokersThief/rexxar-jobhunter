package telemetry

import (
	"context"
	"time"
)

// What the local sinks keep. The types are here, and not in the package of the
// database, because that package imports this one.

// LocalStore keeps telemetry. store.TelemetryDB is the one that there is.
type LocalStore interface {
	// Write adds a batch. A batch that fails is lost.
	Write(ctx context.Context, b Batch) error
	// Prune removes what is too old at now.
	Prune(ctx context.Context, now time.Time) error
}

// Attribute is one attribute of a span or a log record.
type Attribute struct {
	Key   string `json:"k"`
	Value string `json:"v"`
}

// SpanRecord is one span of a trace. ParentID is empty for the first span.
type SpanRecord struct {
	ID, ParentID, Name string
	Start              time.Time
	Duration           time.Duration
	Error              bool
	Attributes         []Attribute
	// Links are the ids of the traces that this span links to.
	Links []string
}

// TraceSummary describes a trace in a list.
type TraceSummary struct {
	ID          string
	Start       time.Time
	Duration    time.Duration
	Operation   string
	Error, Slow bool
}

// LogRecord is a log record of a traced operation.
type LogRecord struct {
	TraceID, SpanID string
	Time            time.Time
	Severity, Body  string
	Attributes      []Attribute
}

// TraceRecord is a trace with its spans, and its logs when it is read.
type TraceRecord struct {
	Trace TraceSummary
	Spans []SpanRecord
	Logs  []LogRecord
}

// MetricPoint is one series of a metric at one time. A gauge has its value in
// Sum. A histogram has the count, sum and buckets of one interval.
type MetricPoint struct {
	Time        time.Time
	Name, Label string
	Failed      bool
	Count       uint64
	Sum         float64
	Bounds      []float64
	Buckets     []uint64
}

// Batch is what is written in one transaction.
type Batch struct {
	Traces []TraceRecord
	Logs   []LogRecord
	Points []MetricPoint
}

// TraceFilter selects traces, the newest first.
type TraceFilter struct {
	Since                time.Time
	ErrorsOnly, SlowOnly bool
	Operation            string
	Limit, Offset        int
}
