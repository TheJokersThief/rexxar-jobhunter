package assess_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assess"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const description = "We are like a family. On-call every second week."

type fakeProvider struct {
	calls []assess.Input
	out   assess.Output
	err   error
}

func (f *fakeProvider) Assess(_ context.Context, in assess.Input) (assess.Output, error) {
	f.calls = append(f.calls, in)
	return f.out, f.err
}

func good() assess.Output {
	return assess.Output{
		WorkMode: "remote", Confidence: 0.8, Fit: "ok", Rationale: "Close to the Goals.",
		RedFlags: []assess.Flag{
			{Reason: "Family talk", Evidence: "like a family", Severity: "warn"},
			{Reason: "Made up", Evidence: "unlimited unpaid overtime", Severity: "high"},
		},
		Model: "served-model", InputTokens: 100, OutputTokens: 20,
	}
}

type fixture struct {
	db       *store.Store
	service  *assess.Service
	provider *fakeProvider
	now      time.Time
	company  int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	company, err := db.CreateCompany(t.Context(), store.NewCompany{Name: "acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{db: db, provider: &fakeProvider{out: good()}, company: company.ID, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	f.service = &assess.Service{
		Store: db, Provider: f.provider, ModelKey: "fake/model", RunCap: 2,
		Now: func() time.Time { return f.now },
	}
	if err := db.SetGoals(t.Context(), "A small team, remote."); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) addJob(t *testing.T, external, text string) int64 {
	t.Helper()
	res, err := f.db.UpsertJob(t.Context(), f.company,
		store.FetchedJob{ExternalID: external, Payload: []byte(`{"v":"` + external + text + `"}`)}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.SaveNormalized(t.Context(), res.JobID, 1, "in", store.NormalizedJob{
		Title: "Engineer " + external, Description: text, EmploymentType: "unknown",
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.JobID
}

// drain runs the queue until no item is left, with the clock moved past each
// backoff.
func (f *fixture) drain(t *testing.T) {
	t.Helper()
	runner := queue.New(f.db, queue.Config{Now: func() time.Time { return f.now }})
	runner.Handle(store.AssessKind, f.service.Handle, nil)
	for range 100 {
		ran, err := runner.RunOnce(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !ran {
			f.now = f.now.Add(2 * time.Hour)
			if ran, err = runner.RunOnce(t.Context()); err != nil || !ran {
				return
			}
		}
	}
	t.Fatal("the queue does not drain")
}

func (f *fixture) queue(t *testing.T, id int64) {
	t.Helper()
	if err := f.service.Queue(t.Context(), id); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) get(t *testing.T, id int64) assess.Result {
	t.Helper()
	got, err := f.service.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func llmFlags(t *testing.T, db *store.Store, id int64) []store.RedFlag {
	t.Helper()
	flags, err := db.JobRedFlags(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return flags
}

func TestAssessmentIsStored(t *testing.T) {
	f := newFixture(t)
	id := f.addJob(t, "1", description)
	f.queue(t, id)
	if got := f.get(t, id); !got.Queued || got.Assessment != nil {
		t.Fatalf("before the run: %+v", got)
	}
	f.drain(t)

	got := f.get(t, id)
	a := got.Assessment
	if got.Queued || got.Stale || a == nil || a.Failed || a.Fit != "ok" || a.WorkMode != "remote" ||
		a.Model != "served-model" || a.InputTokens != 100 || a.OutputTokens != 20 {
		t.Fatalf("after the run: %+v %+v", got, a)
	}
	flags := llmFlags(t, f.db, id)
	if len(flags) != 1 || flags[0].Source != "llm" || flags[0].Evidence != "like a family" {
		t.Fatalf("only the flag with verbatim evidence stays: %+v", flags)
	}
	candidates, err := f.db.JobCandidates(t.Context(), id)
	if err != nil || len(candidates) != 1 || candidates[0] != (store.Candidate{Dimension: "work_mode", Source: "llm", Value: "remote"}) {
		t.Fatalf("candidates %+v %v", candidates, err)
	}
	in := f.provider.calls[0]
	if in.Goals != "A small team, remote." || !strings.Contains(in.JobText, "Engineer 1") || !strings.Contains(in.JobText, description) {
		t.Fatalf("input %+v", in)
	}
	usage, err := f.db.AssessmentUsage(t.Context())
	if err != nil || usage.InputTokens != 100 || usage.OutputTokens != 20 {
		t.Fatalf("usage %+v %v", usage, err)
	}
}

func TestAssessmentGoesStale(t *testing.T) {
	f := newFixture(t)
	id := f.addJob(t, "1", description)
	f.queue(t, id)
	f.drain(t)

	if err := f.db.SetGoals(t.Context(), "Something else."); err != nil {
		t.Fatal(err)
	}
	if got := f.get(t, id); !got.Stale || got.Assessment == nil {
		t.Fatalf("a Goals change must make it stale and keep it: %+v", got)
	}
	f.queue(t, id)
	f.drain(t)
	if f.get(t, id).Stale {
		t.Fatal("a re-run replaces it")
	}

	f.service.ModelKey = "fake/other"
	if !f.get(t, id).Stale {
		t.Fatal("a model change must make it stale")
	}
	f.service.ModelKey = "fake/model"
	f.addJob(t, "1", "New text.")
	if !f.get(t, id).Stale {
		t.Fatal("a new Snapshot must make it stale")
	}
}

func TestInvalidOutputFailsWithoutPartialResults(t *testing.T) {
	for name, spoil := range map[string]func(*fakeProvider){
		"fit":        func(p *fakeProvider) { p.out.Fit = "great" },
		"work mode":  func(p *fakeProvider) { p.out.WorkMode = "moon" },
		"severity":   func(p *fakeProvider) { p.out.RedFlags[0].Severity = "fatal" },
		"confidence": func(p *fakeProvider) { p.out.Confidence = 7 },
		"refusal":    func(p *fakeProvider) { p.err = errors.New("the model refused") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			spoil(f.provider)
			id := f.addJob(t, "1", description)
			f.queue(t, id)
			f.drain(t)

			got := f.get(t, id)
			a := got.Assessment
			if a == nil || !a.Failed || a.Error == "" || a.Fit != "" || got.Queued {
				t.Fatalf("got %+v %+v", got, a)
			}
			if len(f.provider.calls) != 5 {
				t.Fatalf("%d calls, want the 5 attempts of the queue", len(f.provider.calls))
			}
			if flags := llmFlags(t, f.db, id); len(flags) != 0 {
				t.Fatalf("partial results: %+v", flags)
			}
			failed, err := f.db.FailedAssessments(t.Context(), 10)
			if err != nil || len(failed) != 1 || failed[0].JobID != id {
				t.Fatalf("failed list %+v %v", failed, err)
			}
			usage, err := f.db.AssessmentUsage(t.Context())
			if err != nil || usage.InputTokens != 500 {
				t.Fatalf("every attempt costs tokens: %+v %v", usage, err)
			}

			// The retry brings the dead item back.
			f.provider.err, f.provider.out = nil, good()
			f.queue(t, id)
			f.drain(t)
			if a := f.get(t, id).Assessment; a.Failed || a.Error != "" || a.Fit != "ok" {
				t.Fatalf("after the retry: %+v", a)
			}
		})
	}
}

func TestAFailedRerunKeepsTheResult(t *testing.T) {
	f := newFixture(t)
	id := f.addJob(t, "1", description)
	f.queue(t, id)
	f.drain(t)
	f.provider.err = errors.New("boom")
	f.queue(t, id)
	f.drain(t)

	a := f.get(t, id).Assessment
	if !a.Failed || a.Fit != "ok" || len(llmFlags(t, f.db, id)) != 1 {
		t.Fatalf("got %+v", a)
	}
}

func TestQueueManyKeepsTheRunCap(t *testing.T) {
	f := newFixture(t)
	var ids []int64
	for _, external := range []string{"1", "2", "3", "4"} {
		ids = append(ids, f.addJob(t, external, description))
	}
	for i, want := range []int{2, 0, 0} {
		got, err := f.service.QueueMany(t.Context(), ids)
		if err != nil || got != want {
			t.Fatalf("click %d queued %d (%v), want %d", i, got, err, want)
		}
	}
	f.drain(t)
	// The next run takes the Jobs that have no current Assessment.
	if got, err := f.service.QueueMany(t.Context(), ids); err != nil || got != 2 {
		t.Fatalf("second run queued %d (%v)", got, err)
	}
	f.drain(t)
	if got, err := f.service.QueueMany(t.Context(), ids); err != nil || got != 0 {
		t.Fatalf("all current, queued %d (%v)", got, err)
	}
	if len(f.provider.calls) != 4 {
		t.Fatalf("%d calls", len(f.provider.calls))
	}
}

func TestQueueingTwiceMakesOneItem(t *testing.T) {
	f := newFixture(t)
	id := f.addJob(t, "1", description)
	f.queue(t, id)
	f.queue(t, id)
	f.drain(t)
	if len(f.provider.calls) != 1 {
		t.Fatalf("%d calls", len(f.provider.calls))
	}
}

func TestLongJobTextIsCut(t *testing.T) {
	f := newFixture(t)
	f.queue(t, f.addJob(t, "1", strings.Repeat("é", 100_000)))
	f.drain(t)
	if got := f.provider.calls[0].JobText; len(got) > 64<<10 || !strings.HasSuffix(got, "é") {
		t.Fatalf("%d bytes", len(got))
	}
}

// The model reads labels that the posting does not have. A quote of one is not
// evidence.
func TestEvidenceIsFromThePostingNotItsLabels(t *testing.T) {
	f := newFixture(t)
	quote := func(evidence string) assess.Flag {
		return assess.Flag{Reason: evidence, Evidence: evidence, Severity: "info"}
	}
	f.provider.out.RedFlags = []assess.Flag{
		quote("Title: Engineer"), quote("Locations: "), quote("Engineer 1\nLocations"),
		quote("Engineer 1"), quote("every second week"),
	}
	id := f.addJob(t, "1", description)
	f.queue(t, id)
	f.drain(t)

	var kept []string
	for _, flag := range llmFlags(t, f.db, id) {
		kept = append(kept, flag.Evidence)
	}
	slices.Sort(kept)
	if !slices.Equal(kept, []string{"Engineer 1", "every second week"}) {
		t.Fatalf("kept %q", kept)
	}
}

type stoppingProvider struct {
	stop context.CancelFunc
}

func (p stoppingProvider) Assess(context.Context, assess.Input) (assess.Output, error) {
	p.stop()
	return good(), nil
}

// The answer is paid for, so a shutdown must not lose it.
func TestAnAnswerIsSavedDuringAShutdown(t *testing.T) {
	f := newFixture(t)
	id := f.addJob(t, "1", description)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	f.service.Provider = stoppingProvider{stop}

	item := store.WorkItem{Payload: fmt.Sprintf(`{"job_id":%d}`, id), Attempts: 1, MaxAttempts: 5}
	if err := f.service.Handle(ctx, item); err != nil {
		t.Fatal(err)
	}
	if got := f.get(t, id); got.Assessment == nil || got.Assessment.Fit != "ok" {
		t.Fatalf("got %+v", got)
	}
}
