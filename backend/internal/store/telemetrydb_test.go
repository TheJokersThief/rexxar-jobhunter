package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

func openTelemetry(t *testing.T, path string, maxBytes int64) *TelemetryDB {
	t.Helper()
	d, err := OpenTelemetry(t.Context(), path, maxBytes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func traced(id string, start time.Time, failed, slow bool) telemetry.TraceRecord {
	return telemetry.TraceRecord{
		Trace: telemetry.TraceSummary{ID: id, Start: start, Duration: time.Second, Operation: "op " + id, Error: failed, Slow: slow},
		Spans: []telemetry.SpanRecord{{
			ID: "s" + id, Name: "op " + id, Start: start, Duration: time.Second,
			Attributes: []telemetry.Attribute{{Key: "k", Value: strings.Repeat("v", 2000)}},
		}},
	}
}

func listed(t *testing.T, d *TelemetryDB, f telemetry.TraceFilter) []string {
	t.Helper()
	traces, err := d.Traces(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, tr := range traces {
		out = append(out, tr.ID)
	}
	return out
}

func TestTelemetrySurvivesARestartAndFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	now := time.Now()
	d := openTelemetry(t, path, 1<<24)
	err := d.Write(t.Context(), telemetry.Batch{
		Traces: []telemetry.TraceRecord{traced("a", now.Add(-time.Minute), true, false), traced("b", now, false, true)},
		Logs:   []telemetry.LogRecord{{TraceID: "a", SpanID: "sa", Time: now, Severity: "ERROR", Body: "failed"}},
		Points: []telemetry.MetricPoint{{Time: now, Name: "m", Label: "l", Count: 2, Sum: 3, Bounds: []float64{1}, Buckets: []uint64{1, 1}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	d = openTelemetry(t, path, 1<<24)
	if got := listed(t, d, telemetry.TraceFilter{Limit: 10}); strings.Join(got, " ") != "b a" {
		t.Errorf("traces %v", got)
	}
	if got := listed(t, d, telemetry.TraceFilter{Limit: 10, ErrorsOnly: true}); strings.Join(got, " ") != "a" {
		t.Errorf("errors %v", got)
	}
	if got := listed(t, d, telemetry.TraceFilter{Limit: 10, SlowOnly: true}); strings.Join(got, " ") != "b" {
		t.Errorf("slow %v", got)
	}
	if got := listed(t, d, telemetry.TraceFilter{Limit: 10, Operation: "op a"}); strings.Join(got, " ") != "a" {
		t.Errorf("operation %v", got)
	}
	if got := listed(t, d, telemetry.TraceFilter{Limit: 1, Offset: 1}); strings.Join(got, " ") != "a" {
		t.Errorf("page %v", got)
	}
	ops, err := d.Operations(t.Context(), time.Time{})
	if err != nil || strings.Join(ops, ",") != "op a,op b" {
		t.Errorf("operations %v %v", ops, err)
	}
	one, ok, err := d.Trace(t.Context(), "a")
	if err != nil || !ok || len(one.Spans) != 1 || len(one.Logs) != 1 || one.Spans[0].Attributes[0].Key != "k" {
		t.Errorf("trace %+v %v %v", one.Trace, ok, err)
	}
	if _, ok, err := d.Trace(t.Context(), "none"); ok || err != nil {
		t.Errorf("unknown trace %v %v", ok, err)
	}
	points, err := d.Points(t.Context(), now.Add(-time.Hour))
	if err != nil || len(points) != 1 || points[0].Sum != 3 || len(points[0].Buckets) != 2 {
		t.Errorf("points %+v %v", points, err)
	}
}

func TestTelemetryKeepsSeventyTwoHours(t *testing.T) {
	d := openTelemetry(t, filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	now := time.Now()
	old := now.Add(-73 * time.Hour)
	err := d.Write(t.Context(), telemetry.Batch{
		Traces: []telemetry.TraceRecord{traced("old", old, true, true), traced("new", now.Add(-71*time.Hour), false, false)},
		Logs:   []telemetry.LogRecord{{TraceID: "old", Time: old}},
		Points: []telemetry.MetricPoint{{Time: old, Name: "m"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Prune(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, d, telemetry.TraceFilter{Limit: 10}); strings.Join(got, " ") != "new" {
		t.Errorf("traces %v", got)
	}
	var left int
	if err := d.conn.QueryRowContext(t.Context(),
		"SELECT (SELECT COUNT(*) FROM spans) + (SELECT COUNT(*) FROM logs) + (SELECT COUNT(*) FROM points)").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Errorf("%d rows left, want the span of the new trace", left)
	}
}

// The file stays under the cap, and ordinary traces go before errors and slow ones.
func TestTelemetryHasASizeCap(t *testing.T) {
	const maxBytes = 1 << 20
	path := filepath.Join(t.TempDir(), "telemetry.db")
	d := openTelemetry(t, path, maxBytes)
	now := time.Now()
	if err := d.Write(t.Context(), telemetry.Batch{Traces: []telemetry.TraceRecord{traced("failed", now.Add(-time.Hour), true, false)}}); err != nil {
		t.Fatal(err)
	}
	for i := range 2000 {
		id := "t" + strings.Repeat("x", i%7) + time.Duration(i).String()
		if err := d.Write(t.Context(), telemetry.Batch{Traces: []telemetry.TraceRecord{traced(id, now, false, false)}}); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxBytes {
		t.Fatalf("size %d, %v", info.Size(), err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	d = openTelemetry(t, path, maxBytes)
	if got := listed(t, d, telemetry.TraceFilter{Limit: 10, ErrorsOnly: true}); strings.Join(got, " ") != "failed" {
		t.Errorf("the error trace went: %v", got)
	}
}

func TestACorruptTelemetryFileIsSetAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	if err := os.WriteFile(path, []byte(strings.Repeat("not a database ", 1000)), 0o600); err != nil {
		t.Fatal(err)
	}
	d := openTelemetry(t, path, 1<<24)
	if err := d.Write(t.Context(), telemetry.Batch{Traces: []telemetry.TraceRecord{traced("a", time.Now(), false, false)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Error(err)
	}
}

// Damage that appears while the server runs.
func TestATelemetryFileThatBreaksIsRecreated(t *testing.T) {
	d := openTelemetry(t, filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	ctx := context.Background()
	if _, err := d.conn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	d.conn.SetMaxIdleConns(0)
	if err := os.WriteFile(d.path, []byte(strings.Repeat("garbage", 5000)), 0o600); err != nil {
		t.Fatal(err)
	}
	batch := telemetry.Batch{Traces: []telemetry.TraceRecord{traced("a", time.Now(), false, false)}}
	if err := d.Write(ctx, batch); err == nil {
		t.Fatal("no error for a broken file")
	}
	if err := d.Write(ctx, batch); err != nil {
		t.Fatal(err)
	}
}

func TestATelemetryFileThatCouldNotBeMadeAgainIsTriedAgain(t *testing.T) {
	d := openTelemetry(t, filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	// As after a full disk: the old connection is closed and there is no new one.
	if err := d.conn.Close(); err != nil {
		t.Fatal(err)
	}
	d.broken = true
	batch := telemetry.Batch{Traces: []telemetry.TraceRecord{traced("a", time.Now(), false, false)}}
	if err := d.Write(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
}

func TestPruneRecreatesABrokenTelemetryFile(t *testing.T) {
	d := openTelemetry(t, filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	if _, err := d.conn.ExecContext(t.Context(), "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	d.conn.SetMaxIdleConns(0)
	if err := os.WriteFile(d.path, []byte(strings.Repeat("garbage", 5000)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Prune(t.Context(), time.Now()); err == nil {
		t.Fatal("no error for a broken file")
	}
	if err := d.Prune(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestPruneKeepsTheLogsOfWorkThatStillRuns(t *testing.T) {
	d := openTelemetry(t, filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	now := time.Now()
	err := d.Write(t.Context(), telemetry.Batch{Logs: []telemetry.LogRecord{
		{TraceID: "running", Time: now.Add(-time.Minute)}, {TraceID: "dropped", Time: now.Add(-2 * time.Hour)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Prune(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := d.conn.QueryRowContext(t.Context(), "SELECT group_concat(trace_id) FROM logs").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "running" {
		t.Errorf("logs of %q left", left)
	}
}

func TestTheSizeCapKeepsPointsWhenOnlyFailedTracesRemain(t *testing.T) {
	d := openTelemetry(t, filepath.Join(t.TempDir(), "telemetry.db"), 1<<20)
	now := time.Now()
	points := make([]telemetry.MetricPoint, 100)
	for i := range points {
		points[i] = telemetry.MetricPoint{Time: now, Name: "m"}
	}
	if err := d.Write(t.Context(), telemetry.Batch{Points: points}); err != nil {
		t.Fatal(err)
	}
	for i := range 1000 {
		trace := traced(fmt.Sprint(i), now, true, false)
		if err := d.Write(t.Context(), telemetry.Batch{Traces: []telemetry.TraceRecord{trace}}); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	left, err := d.Points(t.Context(), time.Time{})
	if err != nil || len(left) < 10 {
		t.Errorf("%d points left, %v", len(left), err)
	}
}
