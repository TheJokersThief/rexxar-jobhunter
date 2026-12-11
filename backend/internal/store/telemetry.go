package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/XSAM/otelsql"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// openTraced is sql.Open with traces and metrics. A statement is recorded as it
// is written, with its placeholders, and never with its values.
func openTraced(dsn string) (*sql.DB, error) {
	return otelsql.Open("sqlite", dsn,
		otelsql.WithAttributes(attribute.String("db.system.name", "sqlite")),
		otelsql.WithSpanNameFormatter(spanName),
		otelsql.WithSpanOptions(otelsql.SpanOptions{
			DisableErrSkip: true, OmitConnResetSession: true, OmitConnPrepare: true, OmitRows: true,
			OmitConnectorConnect: true,
			// The queue looks for work all the time. A statement that belongs to
			// no request or job gets no span, only a metric.
			SpanFilter: func(ctx context.Context, _ otelsql.Method, _ string, _ []driver.NamedValue) bool {
				return trace.SpanContextFromContext(ctx).IsValid()
			},
		}))
}

// spanName names a statement after its sqlc name, or after its first word.
func spanName(_ context.Context, method otelsql.Method, query string) string {
	if name, ok := strings.CutPrefix(query, "-- name: "); ok {
		name, _, _ = strings.Cut(name, " ")
		return "sqlite " + name
	}
	if words := strings.Fields(query); len(words) > 0 {
		return "sqlite " + strings.ToUpper(words[0])
	}
	return string(method)
}

// links remembers which span queued a work item, in memory only: an item of an
// earlier run has no link.
type links struct {
	mu    sync.Mutex
	spans map[string]trace.SpanContext
}

const maxLinks = 10_000

func (l *links) remember(ctx context.Context, kind, payload string) {
	span := trace.SpanContextFromContext(ctx)
	// A span that is not exported can still be in the local telemetry.
	if !span.IsSampled() && !trace.SpanFromContext(ctx).IsRecording() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.spans == nil {
		l.spans = map[string]trace.SpanContext{}
	}
	if len(l.spans) < maxLinks {
		l.spans[kind+" "+payload] = span
	}
}

// EnqueuedBy returns the span that queued the item. It is not valid when that is
// not known.
func (s *Store) EnqueuedBy(item WorkItem) trace.SpanContext {
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	return s.links.spans[item.Kind+" "+item.Payload]
}

// ForgetLink drops the link of an item that does not run again.
func (s *Store) ForgetLink(item WorkItem) {
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	delete(s.links.spans, item.Kind+" "+item.Payload)
}

// KindDepth is the work of one kind that waits or runs.
type KindDepth struct {
	Kind  string
	Count int64
	// OldestDue is zero when no item is due.
	OldestDue time.Time
}

// QueueDepths returns the kinds that have work at now.
func (s *Store) QueueDepths(ctx context.Context, now time.Time) (_ []KindDepth, err error) {
	rows, err := s.conn.QueryContext(ctx,
		`SELECT kind, COUNT(*), MIN(CASE WHEN run_after <= ? THEN run_after END)
		 FROM work_items WHERE status IN ('queued', 'leased') GROUP BY kind`, formatTime(now))
	if err != nil {
		return nil, fmt.Errorf("queue depths: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var out []KindDepth
	for rows.Next() {
		var depth KindDepth
		var oldest sql.NullString
		if err := rows.Scan(&depth.Kind, &depth.Count, &oldest); err != nil {
			return nil, fmt.Errorf("queue depths: %w", err)
		}
		if oldest.Valid {
			if depth.OldestDue, err = parseTime(oldest.String); err != nil {
				return nil, fmt.Errorf("queue depths: %w", err)
			}
		}
		out = append(out, depth)
	}
	return out, rows.Err()
}
