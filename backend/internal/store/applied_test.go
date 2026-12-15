package store

import (
	"testing"
	"time"
)

func seedAppliedJob(t *testing.T, s *Store) int64 {
	t.Helper()
	res, err := s.UpsertJob(t.Context(), addCompany(t, s, "acme"), FetchedJob{"a1", "https://x/a1", []byte("v1")}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return res.JobID
}

func TestAppliedClearsStar(t *testing.T) {
	ctx := t.Context()
	s := openJobsStore(t)
	id := seedAppliedJob(t, s)
	if err := s.SetJobStarred(ctx, id, true, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetJobApplied(ctx, id, true, t0); err != nil {
		t.Fatal(err)
	}
	stars, err := s.StarTimes(ctx)
	if err != nil || len(stars) != 0 {
		t.Errorf("stars = %v, %v", stars, err)
	}
	applied, err := s.AppliedTimes(ctx)
	if at, ok := applied[id]; err != nil || !ok || !at.Equal(t0) {
		t.Errorf("applied = %v, %v", applied, err)
	}
	if err := s.SetJobApplied(ctx, id, false, t0); err != nil {
		t.Fatal(err)
	}
	if applied, _ = s.AppliedTimes(ctx); len(applied) != 0 {
		t.Errorf("applied after unmark = %v", applied)
	}
	if stars, _ = s.StarTimes(ctx); len(stars) != 0 {
		t.Errorf("star came back: %v", stars)
	}
}

func TestAppliedTwiceKeepsTime(t *testing.T) {
	ctx := t.Context()
	s := openJobsStore(t)
	id := seedAppliedJob(t, s)
	if err := s.SetJobApplied(ctx, id, true, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetJobApplied(ctx, id, true, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	applied, err := s.AppliedTimes(ctx)
	if at := applied[id]; err != nil || !at.Equal(t0) {
		t.Errorf("applied = %v, %v", applied, err)
	}
}

func TestAppliedMigrationDownUp(t *testing.T) {
	ctx := t.Context()
	s := openJobsStore(t)
	id := seedAppliedJob(t, s)
	if _, err := s.provider.DownTo(ctx, 16); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := s.provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	if err := s.SetJobApplied(ctx, id, true, t0); err != nil {
		t.Fatal(err)
	}
	if applied, err := s.AppliedTimes(ctx); err != nil || len(applied) != 1 {
		t.Errorf("applied = %v, %v", applied, err)
	}
}

func TestJobsByIDApplied(t *testing.T) {
	ctx := t.Context()
	s := openJobsStore(t)
	cid := addCompany(t, s, "acme")
	a, err := s.UpsertJob(ctx, cid, FetchedJob{"a1", "https://x/a1", []byte("v1")}, t0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.UpsertJob(ctx, cid, FetchedJob{"b1", "https://x/b1", []byte("v1")}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetJobApplied(ctx, a.JobID, true, t0); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.JobsByID(ctx, []int64{a.JobID, b.JobID})
	if err != nil || len(jobs) != 2 {
		t.Fatalf("jobs = %+v, %v", jobs, err)
	}
	if !jobs[0].Applied || jobs[1].Applied {
		t.Errorf("applied = %v, %v", jobs[0].Applied, jobs[1].Applied)
	}
}
