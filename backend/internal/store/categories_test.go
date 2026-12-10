package store_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestJobsByIDWorkModePrecedence(t *testing.T) {
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "A", ATSKind: store.Lever, Slug: "a"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.UpsertJob(t.Context(), c.ID, store.FetchedJob{ExternalID: "1", Payload: []byte("{}")}, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	mode := func() string {
		t.Helper()
		jobs, err := s.JobsByID(t.Context(), []int64{res.JobID})
		if err != nil || len(jobs) != 1 {
			t.Fatalf("jobs = %+v, %v", jobs, err)
		}
		return jobs[0].WorkMode
	}
	save := func(candidates ...store.Candidate) {
		t.Helper()
		if err := s.SaveNormalized(t.Context(), res.JobID, 1, "x", store.NormalizedJob{Candidates: candidates}); err != nil {
			t.Fatal(err)
		}
	}
	candidate := func(source, value string) store.Candidate {
		return store.Candidate{Dimension: "work_mode", Source: source, Value: value}
	}

	if got := mode(); got != "unknown" {
		t.Errorf("no candidate: %q", got)
	}
	save(candidate("keyword", "remote"))
	if got := mode(); got != "remote" {
		t.Errorf("keyword: %q", got)
	}
	assess := func(confidence float64) {
		t.Helper()
		a := store.Assessment{JobID: res.JobID, Fit: "ok", WorkMode: "hybrid", Confidence: confidence}
		if err := s.SaveAssessment(t.Context(), a, nil); err != nil {
			t.Fatal(err)
		}
	}
	shown := func() string {
		t.Helper()
		got, err := s.JobCandidates(t.Context(), res.JobID)
		if err != nil || len(got) == 0 {
			t.Fatalf("candidates = %+v, %v", got, err)
		}
		return got[0].Source
	}
	assess(0.79)
	if got := mode(); got != "remote" || shown() != "keyword" {
		t.Errorf("unsure llm below keyword: %q from %q", got, shown())
	}
	save()
	if got := mode(); got != "hybrid" {
		t.Errorf("unsure llm alone: %q", got)
	}
	save(candidate("keyword", "remote"))
	assess(0.8)
	if got := mode(); got != "hybrid" || shown() != "llm" {
		t.Errorf("sure llm over keyword: %q from %q", got, shown())
	}
	// The normalizer replaces its own sources and keeps the llm value.
	save(candidate("keyword", "remote"), candidate("ats", "onsite"))
	if got := mode(); got != "onsite" {
		t.Errorf("ats over llm: %q", got)
	}
	if got, err := s.JobCandidates(t.Context(), res.JobID); err != nil || len(got) != 3 {
		t.Errorf("candidates = %+v, %v", got, err)
	}
	if err := s.SetJobWorkModeOverride(t.Context(), res.JobID, "remote"); err != nil {
		t.Fatal(err)
	}
	if got := mode(); got != "remote" {
		t.Errorf("override: %q", got)
	}
}

func TestJobsByIDRedFlagsMostSevereFirst(t *testing.T) {
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "A", ATSKind: store.Lever, Slug: "a"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.UpsertJob(t.Context(), c.ID, store.FetchedJob{ExternalID: "1", Payload: []byte("{}")}, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	flag := func(id, severity string) store.RedFlag {
		return store.RedFlag{ID: id, Severity: severity, Reason: "r " + id, Evidence: "e " + id, Source: "rule"}
	}
	err = s.SaveNormalized(t.Context(), res.JobID, 1, "x", store.NormalizedJob{
		RedFlags: []store.RedFlag{flag("a", "info"), flag("b", "high"), flag("c", "warn")},
	})
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := s.JobsByID(t.Context(), []int64{res.JobID})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs = %+v, %v", jobs, err)
	}
	got := jobs[0].RedFlags
	if len(got) != 3 || got[0] != flag("b", "high") || got[1] != flag("c", "warn") || got[2] != flag("a", "info") {
		t.Errorf("flags = %+v", got)
	}
}
