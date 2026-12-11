package telemetryapi_test

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"

	telemetryv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/telemetry/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/telemetry/v1/telemetryv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetryapi"
)

var now = time.Date(2026, 5, 4, 12, 0, 30, 0, time.UTC)

func client(t *testing.T, batch telemetry.Batch) telemetryv1connect.TelemetryServiceClient {
	t.Helper()
	db, err := store.OpenTelemetry(t.Context(), filepath.Join(t.TempDir(), "telemetry.db"), 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Write(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	_, handler := telemetryapi.Handler(db, func() time.Time { return now })
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return telemetryv1connect.NewTelemetryServiceClient(server.Client(), server.URL)
}

func TestHealth(t *testing.T) {
	at := now.Add(-90 * time.Second)
	histogram := func(name, label string, failed bool, count uint64, sum float64, buckets ...uint64) telemetry.MetricPoint {
		return telemetry.MetricPoint{
			Time: at, Name: name, Label: label, Failed: failed, Count: count, Sum: sum,
			Bounds: []float64{0.1, 1}, Buckets: buckets,
		}
	}
	gauge := func(name, label string, value float64) telemetry.MetricPoint {
		return telemetry.MetricPoint{Time: at, Name: name, Label: label, Sum: value}
	}
	c := client(t, telemetry.Batch{Points: []telemetry.MetricPoint{
		histogram("rpc.server.call.duration", "a", false, 9, 1, 9, 0, 0),
		histogram("rpc.server.call.duration", "b", true, 1, 0.5, 0, 1, 0),
		histogram("rexxar.poll.duration", "lever", false, 2, 3, 0, 2, 0),
		histogram("gen_ai.client.operation.duration", "chat", false, 2, 8, 0, 0, 2),
		histogram("gen_ai.client.token.usage", "input", false, 2, 30, 0, 0, 2),
		gauge("rexxar.queue.depth", "poll", 4),
		gauge("rexxar.queue.oldest_age", "poll", 12),
		gauge("go.goroutine.count", "", 21),
		gauge("go.memory.used", "", 3<<20),
	}})
	res, err := c.GetHealth(t.Context(), connect.NewRequest(&telemetryv1.GetHealthRequest{Hours: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Msg.Times); n != 60 {
		t.Fatalf("%d intervals", n)
	}
	got := map[string]float64{}
	for _, s := range res.Msg.Series {
		var total float64
		for _, p := range s.Points {
			total += p.Value
		}
		got[s.Chart+"/"+s.Name] = total
	}
	want := map[string]float64{
		"requests/Succeeded": 9, "requests/Errors": 1,
		// The median is in the first bucket, the 95th percentile in the second.
		"latency/p50": 100.0 * 5 / 9, "latency/p95": 550,
		"polls/lever": 2, "llmTime/chat": 4, "tokens/input": 30,
		"queueDepth/poll": 4, "queueAge/poll": 12,
		"goroutines/Goroutines": 21, "memory/Memory": 3,
	}
	for key, value := range want {
		if diff := got[key] - value; diff > 0.01 || diff < -0.01 {
			t.Errorf("%s = %v, want %v (all %v)", key, got[key], value, got)
		}
	}
	for _, hours := range []int32{0, 73} {
		_, err := c.GetHealth(t.Context(), connect.NewRequest(&telemetryv1.GetHealthRequest{Hours: hours}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%d hours: %v", hours, err)
		}
	}
}

func TestTraces(t *testing.T) {
	var batch telemetry.Batch
	for i := range 51 {
		id := string(rune('A' + i))
		start := now.Add(-time.Duration(i) * time.Second)
		batch.Traces = append(batch.Traces, telemetry.TraceRecord{
			Trace: telemetry.TraceSummary{ID: id, Start: start, Duration: 2 * time.Second, Operation: "op", Slow: true, Error: i == 0},
			Spans: []telemetry.SpanRecord{{
				ID: "root", Name: "op", Start: start, Duration: 2 * time.Second,
			}, {
				ID: "child", ParentID: "root", Name: "inner", Start: start.Add(time.Second), Duration: time.Second,
				Attributes: []telemetry.Attribute{{Key: "k", Value: "v"}}, Links: []string{"B"},
			}},
		})
	}
	batch.Logs = []telemetry.LogRecord{{TraceID: "A", SpanID: "child", Time: now, Severity: "WARN", Body: "slow"}}
	c := client(t, batch)

	first, err := c.ListTraces(t.Context(), connect.NewRequest(&telemetryv1.ListTracesRequest{Hours: 1}))
	if err != nil || len(first.Msg.Traces) != 50 || first.Msg.NextPageToken == "" || len(first.Msg.Operations) != 1 {
		t.Fatalf("first page %v %v", first, err)
	}
	rest, err := c.ListTraces(t.Context(), connect.NewRequest(&telemetryv1.ListTracesRequest{
		Hours: 1, PageToken: first.Msg.NextPageToken,
	}))
	if err != nil || len(rest.Msg.Traces) != 1 || rest.Msg.NextPageToken != "" {
		t.Fatalf("second page %v %v", rest, err)
	}
	failed, err := c.ListTraces(t.Context(), connect.NewRequest(&telemetryv1.ListTracesRequest{Hours: 1, ErrorsOnly: true}))
	if err != nil || len(failed.Msg.Traces) != 1 {
		t.Fatalf("errors %v %v", failed, err)
	}

	one, err := c.GetTrace(t.Context(), connect.NewRequest(&telemetryv1.GetTraceRequest{TraceId: "A"}))
	if err != nil {
		t.Fatal(err)
	}
	child := one.Msg.Spans[1]
	if child.Offset.AsDuration() != time.Second || child.ParentSpanId != "root" || child.Attributes[0].Value != "v" ||
		child.LinkedTraceIds[0] != "B" || one.Msg.Logs[0].Body != "slow" {
		t.Errorf("trace %v", one.Msg)
	}
	_, err = c.GetTrace(t.Context(), connect.NewRequest(&telemetryv1.GetTraceRequest{TraceId: "none"}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("unknown trace: %v", err)
	}
}
