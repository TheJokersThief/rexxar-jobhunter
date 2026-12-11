package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	sqlite "modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

// The telemetry database is a second file, apart from the data of the user: it
// has no part in backups, and it can be deleted at any time. So it has no
// migrations. A file of another version, or a damaged one, is set aside and a
// new one is made. Its statements are not traced.

// TelemetryRetention is how long telemetry is kept.
const TelemetryRetention = 72 * time.Hour

const (
	telemetryVersion = 1
	telemetryPage    = 4096
)

const telemetrySchema = `
CREATE TABLE IF NOT EXISTS traces (
	trace_id TEXT PRIMARY KEY, start_ns INTEGER NOT NULL, duration_ns INTEGER NOT NULL,
	operation TEXT NOT NULL, error INTEGER NOT NULL, slow INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS traces_start ON traces (start_ns);
CREATE TABLE IF NOT EXISTS spans (
	trace_id TEXT NOT NULL, span_id TEXT NOT NULL, parent_id TEXT NOT NULL, name TEXT NOT NULL,
	start_ns INTEGER NOT NULL, duration_ns INTEGER NOT NULL, error INTEGER NOT NULL,
	attributes TEXT NOT NULL, links TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS spans_trace ON spans (trace_id);
CREATE TABLE IF NOT EXISTS logs (
	trace_id TEXT NOT NULL, span_id TEXT NOT NULL, time_ns INTEGER NOT NULL, severity TEXT NOT NULL,
	body TEXT NOT NULL, attributes TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS logs_trace ON logs (trace_id);
CREATE INDEX IF NOT EXISTS logs_time ON logs (time_ns);
CREATE TABLE IF NOT EXISTS points (
	time_ns INTEGER NOT NULL, name TEXT NOT NULL, label TEXT NOT NULL, failed INTEGER NOT NULL,
	count INTEGER NOT NULL, sum REAL NOT NULL, bounds TEXT NOT NULL, buckets TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS points_time ON points (time_ns);
`

// TelemetryDB is the open telemetry database.
type TelemetryDB struct {
	path     string
	maxBytes int64

	// The lock is only for the change of conn when the file is made again.
	mu   sync.RWMutex
	conn *sql.DB
	// broken is set when the file could not be made again, so that the next
	// Write tries once more. Only the goroutine of Write uses it.
	broken bool
}

// OpenTelemetry opens or creates the telemetry database at path, whose file does
// not grow above maxBytes.
func OpenTelemetry(ctx context.Context, path string, maxBytes int64) (*TelemetryDB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve telemetry path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, fmt.Errorf("create telemetry directory: %w", err)
	}
	d := &TelemetryDB{path: abs, maxBytes: maxBytes}
	d.conn, err = d.openOrReplace(ctx)
	if err != nil {
		return nil, fmt.Errorf("open telemetry database: %w", err)
	}
	return d, nil
}

var errDamaged = errors.New("the file is damaged or of another version")

// openOrReplace opens the file, and makes a new one when it is damaged.
func (d *TelemetryDB) openOrReplace(ctx context.Context) (*sql.DB, error) {
	conn, err := d.open(ctx)
	if !damaged(err) {
		return conn, err
	}
	if err := d.setAside(); err != nil {
		return nil, err
	}
	return d.open(ctx)
}

func damaged(err error) bool {
	var e *sqlite.Error
	if errors.As(err, &e) {
		code := e.Code() & 0xff
		return code == sqlitelib.SQLITE_CORRUPT || code == sqlitelib.SQLITE_NOTADB
	}
	return errors.Is(err, errDamaged)
}

func (d *TelemetryDB) open(ctx context.Context) (_ *sql.DB, err error) {
	// The file is made here, so that only the user can read it.
	file, err := os.OpenFile(d.path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: d.path, RawQuery: fmt.Sprintf(
		"_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"+
			"&_pragma=max_page_count(%d)&_pragma=journal_size_limit(%d)", d.maxBytes/telemetryPage, d.maxBytes/16)}
	conn, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = conn.Close()
		}
	}()
	var check string
	if err := conn.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&check); err != nil {
		return nil, err
	}
	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	if check != "ok" || (version != 0 && version != telemetryVersion) {
		return nil, errDamaged
	}
	if _, err := conn.ExecContext(ctx,
		telemetrySchema+fmt.Sprintf("PRAGMA user_version = %d;", telemetryVersion)); err != nil {
		return nil, err
	}
	return conn, nil
}

// setAside keeps one damaged file for a person to look at.
func (d *TelemetryDB) setAside() error {
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(d.path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.Rename(d.path, d.path+".corrupt")
}

// Close releases the database.
func (d *TelemetryDB) Close() error {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.conn.Close()
}

func (d *TelemetryDB) db() *sql.DB {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.conn
}

// Write adds a batch. A batch that fails is lost. When the file is damaged, a
// new one is made for the next batch, and the error is returned. Only one
// goroutine may call Write and Prune.
func (d *TelemetryDB) Write(ctx context.Context, b telemetry.Batch) error {
	if d.broken {
		if err := d.reopen(ctx); err != nil {
			return fmt.Errorf("write telemetry: %w", err)
		}
	}
	err := d.shrink(ctx)
	if err == nil {
		err = d.insert(ctx, b)
	}
	if err != nil {
		return fmt.Errorf("write telemetry: %w", d.repair(ctx, err))
	}
	return nil
}

// repair replaces the file when err says that it is damaged.
func (d *TelemetryDB) repair(ctx context.Context, err error) error {
	if !damaged(err) {
		return err
	}
	d.mu.Lock()
	_ = d.conn.Close()
	d.broken = true
	d.mu.Unlock()
	if moved := d.setAside(); moved != nil {
		return errors.Join(err, moved)
	}
	return errors.Join(err, d.reopen(ctx))
}

func (d *TelemetryDB) reopen(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	conn, err := d.openOrReplace(ctx)
	if err != nil {
		return err
	}
	d.conn, d.broken = conn, false
	return nil
}

func (d *TelemetryDB) insert(ctx context.Context, b telemetry.Batch) (err error) {
	tx, err := d.db().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	exec := func(query string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, query, args...)
		}
	}
	for _, t := range b.Traces {
		s := t.Trace
		// A trace can arrive in two parts, when a caller sends its trace id twice.
		exec(`INSERT INTO traces VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (trace_id) DO UPDATE SET
			duration_ns = max(duration_ns, excluded.duration_ns), error = max(error, excluded.error),
			slow = max(slow, excluded.slow)`,
			s.ID, s.Start.UnixNano(), int64(s.Duration), s.Operation, s.Error, s.Slow)
		for _, span := range t.Spans {
			exec("INSERT INTO spans VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)", s.ID, span.ID, span.ParentID, span.Name,
				span.Start.UnixNano(), int64(span.Duration), span.Error, encode(span.Attributes), encode(span.Links))
		}
	}
	for _, l := range b.Logs {
		exec("INSERT INTO logs VALUES (?, ?, ?, ?, ?, ?)",
			l.TraceID, l.SpanID, l.Time.UnixNano(), l.Severity, l.Body, encode(l.Attributes))
	}
	for _, p := range b.Points {
		exec("INSERT INTO points VALUES (?, ?, ?, ?, ?, ?, ?, ?)", p.Time.UnixNano(), p.Name, p.Label, p.Failed,
			int64(p.Count), p.Sum, encode(p.Bounds), encode(p.Buckets)) //nolint:gosec // A count of one interval.
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func encode(v any) string {
	out, err := json.Marshal(v)
	if err != nil { // A bound that is not a number.
		return "null"
	}
	return string(out)
}

func decode(text string, v any) error { return json.Unmarshal([]byte(text), v) }

func (d *TelemetryDB) used(ctx context.Context) (int64, error) {
	var used int64
	err := d.db().QueryRowContext(ctx,
		"SELECT (page_count - freelist_count) * page_size FROM pragma_page_count, pragma_freelist_count, pragma_page_size").
		Scan(&used)
	return used, err
}

// shrink removes the oldest data when the file is near its cap. Ordinary traces
// go first, so that errors and slow traces stay for as long as possible.
func (d *TelemetryDB) shrink(ctx context.Context) error {
	for {
		used, err := d.used(ctx)
		if err != nil || used < d.maxBytes*8/10 {
			return err
		}
		ordinary, err := d.delete(ctx, `DELETE FROM traces WHERE trace_id IN (SELECT trace_id FROM traces
			WHERE NOT error AND NOT slow ORDER BY start_ns LIMIT (SELECT COUNT(*) / 5 + 1 FROM traces))`)
		if err != nil {
			return err
		}
		removed, err := d.delete(ctx, `DELETE FROM points WHERE rowid IN (SELECT rowid FROM points ORDER BY time_ns
			LIMIT (SELECT COUNT(*) / 10 FROM points))`)
		if err != nil {
			return err
		}
		removed += ordinary
		// Errors and slow traces go when no ordinary one is left. The points
		// must not all go first.
		if ordinary == 0 {
			n, err := d.delete(ctx, `DELETE FROM traces WHERE trace_id IN (SELECT trace_id FROM traces
				ORDER BY start_ns LIMIT (SELECT COUNT(*) / 5 + 1 FROM traces))`)
			if err != nil {
				return err
			}
			removed += n
		}
		orphans, err := d.orphans(ctx, math.MaxInt64)
		if err != nil {
			return err
		}
		if removed+orphans == 0 {
			return nil
		}
	}
}

func (d *TelemetryDB) delete(ctx context.Context, query string, args ...any) (int64, error) {
	result, err := d.db().ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// A log arrives before its trace, which is written when its first span ends.
// A log this new can belong to work that still runs.
const logGrace = time.Hour

// orphans removes the spans whose trace is gone, and such logs from before
// logsBefore.
func (d *TelemetryDB) orphans(ctx context.Context, logsBefore int64) (int64, error) {
	spans, err := d.delete(ctx, "DELETE FROM spans WHERE trace_id NOT IN (SELECT trace_id FROM traces)")
	if err != nil {
		return 0, err
	}
	logs, err := d.delete(ctx,
		"DELETE FROM logs WHERE time_ns < ? AND trace_id NOT IN (SELECT trace_id FROM traces)", logsBefore)
	return spans + logs, err
}

// Prune removes what is older than TelemetryRetention at now.
func (d *TelemetryDB) Prune(ctx context.Context, now time.Time) error {
	if err := d.prune(ctx, now); err != nil {
		return fmt.Errorf("prune telemetry: %w", d.repair(ctx, err))
	}
	return nil
}

func (d *TelemetryDB) prune(ctx context.Context, now time.Time) error {
	before := now.Add(-TelemetryRetention).UnixNano()
	for _, query := range []string{
		"DELETE FROM traces WHERE start_ns < ?",
		"DELETE FROM points WHERE time_ns < ?",
		"DELETE FROM logs WHERE time_ns < ?",
	} {
		if _, err := d.delete(ctx, query, before); err != nil {
			return err
		}
	}
	_, err := d.orphans(ctx, now.Add(-logGrace).UnixNano())
	return err
}

func query[T any](
	ctx context.Context, conn *sql.DB, scan func(*sql.Rows) (T, error), text string, args ...any,
) (out []T, err error) {
	rows, err := conn.QueryContext(ctx, text, args...)
	if err != nil {
		return nil, fmt.Errorf("read telemetry: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("read telemetry: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func nanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func scanTrace(rows *sql.Rows) (telemetry.TraceSummary, error) {
	var t telemetry.TraceSummary
	var start, duration int64
	err := rows.Scan(&t.ID, &start, &duration, &t.Operation, &t.Error, &t.Slow)
	t.Start, t.Duration = time.Unix(0, start), time.Duration(duration)
	return t, err
}

// Traces lists the traces that f selects.
func (d *TelemetryDB) Traces(ctx context.Context, f telemetry.TraceFilter) ([]telemetry.TraceSummary, error) {
	where := []string{"start_ns >= ?"}
	args := []any{nanos(f.Since)}
	if f.ErrorsOnly {
		where = append(where, "error")
	}
	if f.SlowOnly {
		where = append(where, "slow")
	}
	if f.Operation != "" {
		where = append(where, "operation = ?")
		args = append(args, f.Operation)
	}
	return query(ctx, d.db(), scanTrace,
		"SELECT * FROM traces WHERE "+strings.Join(where, " AND ")+" ORDER BY start_ns DESC, trace_id LIMIT ? OFFSET ?",
		append(args, f.Limit, f.Offset)...)
}

// Operations lists the names of the traces since the time.
func (d *TelemetryDB) Operations(ctx context.Context, since time.Time) ([]string, error) {
	return query(ctx, d.db(), func(rows *sql.Rows) (name string, err error) {
		return name, rows.Scan(&name)
	}, "SELECT DISTINCT operation FROM traces WHERE start_ns >= ? ORDER BY operation", nanos(since))
}

// Trace returns one trace. It is false when there is none with the id.
func (d *TelemetryDB) Trace(ctx context.Context, id string) (telemetry.TraceRecord, bool, error) {
	var out telemetry.TraceRecord
	conn := d.db()
	traces, err := query(ctx, conn, scanTrace, "SELECT * FROM traces WHERE trace_id = ?", id)
	if err != nil || len(traces) == 0 {
		return out, false, err
	}
	out.Trace = traces[0]
	out.Spans, err = query(ctx, conn, func(rows *sql.Rows) (telemetry.SpanRecord, error) {
		var s telemetry.SpanRecord
		var start, duration int64
		var attributes, links string
		if err := rows.Scan(&s.ID, &s.ParentID, &s.Name, &start, &duration, &s.Error, &attributes, &links); err != nil {
			return s, err
		}
		s.Start, s.Duration = time.Unix(0, start), time.Duration(duration)
		return s, errors.Join(decode(attributes, &s.Attributes), decode(links, &s.Links))
	}, `SELECT span_id, parent_id, name, start_ns, duration_ns, error, attributes, links
		FROM spans WHERE trace_id = ? ORDER BY start_ns`, id)
	if err != nil {
		return out, false, err
	}
	out.Logs, err = query(ctx, conn, func(rows *sql.Rows) (telemetry.LogRecord, error) {
		l := telemetry.LogRecord{TraceID: id}
		var at int64
		var attributes string
		if err := rows.Scan(&l.SpanID, &at, &l.Severity, &l.Body, &attributes); err != nil {
			return l, err
		}
		l.Time = time.Unix(0, at)
		return l, decode(attributes, &l.Attributes)
	}, "SELECT span_id, time_ns, severity, body, attributes FROM logs WHERE trace_id = ? ORDER BY time_ns", id)
	return out, err == nil, err
}

// Points returns the metric points since the time, the oldest first.
func (d *TelemetryDB) Points(ctx context.Context, since time.Time) ([]telemetry.MetricPoint, error) {
	return query(ctx, d.db(), func(rows *sql.Rows) (telemetry.MetricPoint, error) {
		var p telemetry.MetricPoint
		var at, count int64
		var bounds, buckets string
		if err := rows.Scan(&at, &p.Name, &p.Label, &p.Failed, &count, &p.Sum, &bounds, &buckets); err != nil {
			return p, err
		}
		p.Time, p.Count = time.Unix(0, at), uint64(count) //nolint:gosec // Written from a uint64.
		return p, errors.Join(decode(bounds, &p.Bounds), decode(buckets, &p.Buckets))
	}, "SELECT * FROM points WHERE time_ns >= ? ORDER BY time_ns", nanos(since))
}
