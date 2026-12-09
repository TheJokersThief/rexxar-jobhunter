package normalize_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type env struct {
	t   *testing.T
	s   *store.Store
	n   *normalize.Normalizer
	cid int64
	now time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	s, err := store.Open(t.Context(), t.TempDir()+"/n.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, s: s, n: &normalize.Normalizer{Store: s}, cid: c.ID, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func (e *env) upsert(payload string) store.UpsertResult {
	e.t.Helper()
	res, err := e.s.UpsertJob(e.t.Context(), e.cid, store.FetchedJob{ExternalID: "1", Payload: []byte(payload)}, e.now)
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func (e *env) handle(snapshotID int64) {
	e.t.Helper()
	item := store.WorkItem{Payload: fmt.Sprintf(`{"snapshot_id":%d}`, snapshotID)}
	if err := e.n.Handle(e.t.Context(), item); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) get(jobID int64) store.NormalizedJob {
	e.t.Helper()
	n, err := e.s.GetNormalized(e.t.Context(), jobID)
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestHandleIdempotentAtSameVersion(t *testing.T) {
	e := newEnv(t)
	res := e.upsert(`{"title":"A","location":{"name":"Cork"}}`)
	e.handle(res.SnapshotID)
	if got := e.get(res.JobID); got.Title != "A" || len(got.Locations) != 1 {
		t.Fatalf("got %+v", got)
	}
	version, input, err := e.s.NormalizedState(t.Context(), res.JobID)
	if err != nil || version != normalize.Version || input != fmt.Sprintf("%d:", res.SnapshotID) {
		t.Fatalf("state = %d %q %v", version, input, err)
	}
	// A sentinel with the same state shows whether the second run writes.
	if err := e.s.SaveNormalized(t.Context(), res.JobID, version, input, store.NormalizedJob{Title: "sentinel"}); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)
	if got := e.get(res.JobID); got.Title != "sentinel" {
		t.Errorf("title = %q, second run wrote", got.Title)
	}
	// An older version is normalized again.
	if err := e.s.SaveNormalized(t.Context(), res.JobID, normalize.Version-1, input, store.NormalizedJob{}); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)
	if got := e.get(res.JobID); got.Title != "A" {
		t.Errorf("title = %q after version change", got.Title)
	}
}

func TestHandleDetailArrivalSetsSalary(t *testing.T) {
	e := newEnv(t)
	res := e.upsert(`{"title":"A"}`)
	e.handle(res.SnapshotID)
	if got := e.get(res.JobID); got.SalaryMin != nil {
		t.Fatalf("salary before detail: %+v", got)
	}
	detail := `{"pay_input_ranges":[{"min_cents":100000,"max_cents":200000,"currency_type":"USD"}]}`
	if err := e.s.SaveJobDetail(t.Context(), res.JobID, "u1", []byte(detail), e.now); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)
	got := e.get(res.JobID)
	if got.SalaryMin == nil || *got.SalaryMin != 1000 || *got.SalaryMax != 2000 || got.SalaryCurrency != "USD" {
		t.Errorf("salary = %+v", got)
	}
}

// A board without updated_at gives the detail an empty source time.
func TestHandleDetailWithoutSourceTimeSetsSalary(t *testing.T) {
	e := newEnv(t)
	res := e.upsert(`{"title":"A"}`)
	e.handle(res.SnapshotID)
	detail := `{"pay_input_ranges":[{"min_cents":100000,"max_cents":200000,"currency_type":"USD"}]}`
	if err := e.s.SaveJobDetail(t.Context(), res.JobID, "", []byte(detail), e.now); err != nil {
		t.Fatal(err)
	}
	e.handle(res.SnapshotID)
	if got := e.get(res.JobID); got.SalaryMin == nil {
		t.Errorf("salary = %+v", got)
	}
}

func TestHandleStaleSnapshotIgnored(t *testing.T) {
	e := newEnv(t)
	old := e.upsert(`{"title":"old"}`)
	e.upsert(`{"title":"new"}`)
	e.handle(old.SnapshotID)
	if v, _, err := e.s.NormalizedState(t.Context(), old.JobID); err != nil || v != 0 {
		t.Errorf("version = %d, %v; want untouched", v, err)
	}
}

func TestHandleMissingAndBadPayload(t *testing.T) {
	e := newEnv(t)
	e.handle(999)
	if err := e.n.Handle(t.Context(), store.WorkItem{Payload: `nope`}); err == nil {
		t.Error("bad payload: no error")
	}
	if _, err := e.s.GetSnapshot(t.Context(), 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetSnapshot err = %v", err)
	}
	if _, err := e.s.GetNormalized(t.Context(), 999); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetNormalized err = %v", err)
	}
}
