package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/backup"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/config"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/poll"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

// keptLogs keeps what is exported, as text.
type keptLogs struct {
	mu   sync.Mutex
	text strings.Builder
}

func (k *keptLogs) Export(_ context.Context, records []sdklog.Record) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, r := range records {
		fmt.Fprintf(&k.text, "log %s trace=%s", r.Body().String(), r.TraceID())
		r.WalkAttributes(func(a attribute.KeyValue) bool {
			fmt.Fprintf(&k.text, " %s=%s", a.Key, a.Value.String())
			return true
		})
		k.text.WriteString("\n")
	}
	return nil
}
func (k *keptLogs) Shutdown(context.Context) error   { return nil }
func (k *keptLogs) ForceFlush(context.Context) error { return nil }

// keptSpans keeps the spans after a shutdown, which empties tracetest's own.
type keptSpans struct{ *tracetest.InMemoryExporter }

func (keptSpans) Shutdown(context.Context) error { return nil }

// A whole flow with a canary in each private text: none of them is exported.
func TestNoPrivateTextIsExported(t *testing.T) {
	const (
		jobText  = "CANARY-JOBTEXT"
		goals    = "CANARY-GOALS"
		reply    = "CANARY-REPLY"
		apiKey   = "CANARY-APIKEY" //nolint:gosec // Not a key.
		token    = "CANARY-TOKEN"
		query    = "CANARY-QUERY"
		sqlText  = "CANARY-SQL"
		header   = "CANARY-HEADER"
		panicked = "CANARY-LIBRARY"
	)
	canaries := []string{jobText, goals, reply, apiKey, token, query, sqlText, header, panicked}
	for _, name := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "OTEL_SDK_DISABLED", "OTEL_TRACES_SAMPLER",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "authorization="+header)

	spans, reader, logs := keptSpans{tracetest.NewInMemoryExporter()}, sdkmetric.NewManualReader(), &keptLogs{}
	localPath := filepath.Join(t.TempDir(), "telemetry.db")
	local, err := store.OpenTelemetry(t.Context(), localPath, 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	tel := telemetry.Setup(t.Context(), telemetry.Config{
		Version: "test", Local: local, SpanExporters: []sdktrace.SpanExporter{spans},
		MetricReaders: []sdkmetric.Reader{reader}, LogExporters: []sdklog.Exporter{logs},
	})
	var stdout bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(tel.LogHandler(slog.NewJSONHandler(&stdout, nil))))
	defer slog.SetDefault(previous)

	board := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Traceparent") != "" {
			t.Error("the job board got a trace header")
		}
		if strings.Contains(r.URL.Path, "missing") {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprintf(w, `[{"id":"1","text":"Engineer %[1]s","hostedUrl":"https://example.com/1?k=%[2]s",
			"descriptionPlain":"%[1]s","categories":{"location":"Remote"}}]`, jobText, query)
	}))
	defer board.Close()
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Traceparent") != "" {
			t.Error("the LLM got a trace header")
		}
		answer, _ := json.Marshal(map[string]any{
			"work_mode": "remote", "work_mode_confidence": 0.9, "red_flags": []any{}, "fit": "strong", "fit_rationale": reply,
		})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "m1", "usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 7},
			"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": string(answer)}}},
		})
	}))
	defer llm.Close()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	cfg := config.Config{
		AccessToken: token, MCP: true, LLMProvider: "openai", LLMModel: "m1", LLMBaseURL: llm.URL, LLMAPIKey: apiKey, LLMRunCap: 5,
	}
	assessor, err := assessService(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	client := &ats.Client{LeverURL: board.URL}
	app := httptest.NewServer(telemetry.Handler(routes(cfg, db, client, nil, assessor, local)))
	defer app.Close()
	unobserve := queue.ObserveDepth(db)
	defer unobserve()

	post := func(path, body string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, app.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}
	post("/rexxar.company.v1.CompanyService/AddCompany", `{"atsKind":"ATS_KIND_LEVER","slug":"acme","name":"Acme"}`)
	post("/rexxar.company.v1.CompanyService/AddCompany?q="+query, `{"atsKind":"ATS_KIND_LEVER","slug":"missing"}`)
	post("/rexxar.assess.v1.AssessService/SetGoals", `{"goals":"`+goals+`"}`)
	// The view reads what is stored, and its calls are not stored.
	post("/rexxar.telemetry.v1.TelemetryService/ListTraces", `{"hours":1,"operation":"`+query+`"}`)
	post("/rexxar.ruleset.v1.RuleSetService/CreateRuleSet", `{"name":"`+goals+`","yaml":"`+jobText+`: ["}`)
	post("/jobs?token="+query, "")
	post("/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"query","arguments":{"sql":"SELECT '`+sqlText+`'"}}}`)
	post("/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"query","arguments":{"sql":"`+sqlText+`"}}}`)
	post("/mcp", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"`+sqlText+`","arguments":{}}}`)

	poller := poll.NewPoller(db, client)
	runner := queue.New(db, queue.Config{Workers: 1})
	runner.Handle("poll", poller.HandlePoll, poller.HostOf)
	runner.Handle("normalize", (&normalize.Normalizer{Store: db}).Handle, nil)
	drain := func(r *queue.Runner) {
		t.Helper()
		for {
			ran, err := r.RunOnce(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !ran {
				return
			}
		}
	}
	drain(runner)
	post("/rexxar.assess.v1.AssessService/AssessJob", `{"jobId":"1"}`)
	drain(assessRunner(db, assessor))
	backups := backup.Dir{Path: t.TempDir(), Keep: 1, Now: time.Now}
	if err := backups.Daily(t.Context(), db.Snapshot); err != nil {
		t.Fatal(err)
	}
	logged, op := telemetry.Start(t.Context(), "logged", "", nil)
	slog.ErrorContext(logged, "poll: record failure", "err", fmt.Errorf("secret %s", jobText), "path", query)
	op.End()
	otel.Handle(fmt.Errorf("collector said %s", header))
	// A library, such as net/http after a panic, logs with the log package.
	log.Printf("http: panic serving: %s", panicked)

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &metrics); err != nil {
		t.Fatal(err)
	}
	app.Close()
	tel.Shutdown(t.Context())

	var all strings.Builder
	all.WriteString(logs.text.String())
	encoded, err := json.Marshal(metrics)
	if err != nil {
		t.Fatal(err)
	}
	all.Write(encoded)
	names := map[string]bool{}
	var links int
	for _, s := range spans.GetSpans() {
		names[s.Name] = true
		if s.Name == "process assess" && len(s.Links) == 0 {
			t.Error("the Assessment does not link to the call that queued it")
		}
		links += len(s.Links)
		fmt.Fprintf(&all, "\nspan %s %q", s.Name, s.Status.Description)
		for _, a := range s.Attributes {
			fmt.Fprintf(&all, " %s=%s", a.Key, a.Value.String())
		}
		for _, e := range s.Events {
			for _, a := range e.Attributes {
				fmt.Fprintf(&all, " event %s=%s", a.Key, a.Value.String())
			}
		}
	}
	for _, canary := range canaries {
		for line := range strings.SplitSeq(all.String(), "\n") {
			if strings.Contains(line, canary) {
				t.Errorf("exported %s: %.300s", canary, line)
				break
			}
		}
	}
	if strings.Contains(all.String(), "?") && strings.Contains(all.String(), "url.query") {
		t.Error("a query string is exported")
	}

	// The telemetry database holds only what is scrubbed.
	stored, err := local.Traces(t.Context(), telemetry.TraceFilter{Limit: 1000})
	if err != nil || len(stored) == 0 {
		t.Fatalf("no stored traces: %v", err)
	}
	var records int
	for _, s := range stored {
		if strings.HasPrefix(s.Operation, "rexxar.telemetry.") {
			t.Errorf("the view stored its own call %s", s.Operation)
		}
		one, _, err := local.Trace(t.Context(), s.ID)
		if err != nil {
			t.Fatal(err)
		}
		records += len(one.Logs)
	}
	if records == 0 {
		t.Error("no stored log")
	}
	if err := local.Close(); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(localPath + "*")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		content, err := os.ReadFile(file) //nolint:gosec // A file of the test.
		if err != nil {
			t.Fatal(err)
		}
		for _, canary := range canaries {
			if bytes.Contains(content, []byte(canary)) {
				t.Errorf("%s is in %s", canary, filepath.Base(file))
			}
		}
	}

	// The flow did reach each part, so the check above means something.
	for _, name := range []string{
		"POST /rexxar.*", "POST /mcp", "rexxar.company.v1.CompanyService/AddCompany", "tools/call query",
		"process poll", "process normalize", "process assess", "poll board", "GET", "POST", "normalize", "chat m1", "backup",
		"sqlite InsertJob", "sqlite read-only query",
	} {
		if !names[name] {
			t.Errorf("no span %q in %v", name, names)
		}
	}
	for _, name := range []string{
		"http.server.request.duration", "rpc.server", "http.client.request.duration", "db.client.operation.duration",
		"messaging.process.duration", "rexxar.queue.depth", "rexxar.queue.oldest_age", "rexxar.poll.duration",
		"gen_ai.client.token.usage", "gen_ai.client.operation.duration", "mcp.server.operation.duration",
		"rexxar.backup.duration", "go.goroutine.count",
	} {
		if !strings.Contains(string(encoded), `"Name":"`+name) {
			t.Errorf("no metric %q", name)
		}
	}
	if links == 0 {
		t.Error("no job links to what queued it")
	}
	if !strings.Contains(stdout.String(), `"trace_id"`) {
		t.Error("stdout has no trace_id")
	}
	if os.Getenv("SHOW_SIGNALS") != "" {
		t.Log(all.String())
	}
}
