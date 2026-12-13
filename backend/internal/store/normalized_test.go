package store_test

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func TestSaveNormalizedSurvivesPoll(t *testing.T) {
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Acme", ATSKind: store.Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	job := store.FetchedJob{ExternalID: "1", Payload: []byte(`{"v":1}`)}
	res, err := s.UpsertJob(t.Context(), c.ID, job, now)
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := int64(1), int64(2)
	want := store.NormalizedJob{
		Title: "T", Department: "D", Team: "M", Description: "x",
		Locations: []store.Location{{Raw: "a", Country: "b", Region: "c", City: "d"}, {Raw: "e"}},
		SalaryMin: &lo, SalaryMax: &hi, SalaryCurrency: "USD", SalaryPeriod: "year", EmploymentType: "unknown",
		BoardCreatedAt: &now, BoardUpdatedAt: &now,
	}
	// The second save replaces the locations.
	for range 2 {
		if err := s.SaveNormalized(t.Context(), res.JobID, 1, "k", want); err != nil {
			t.Fatal(err)
		}
	}
	// Both an unchanged and a changed payload must keep what the normalizer wrote.
	for _, payload := range []string{`{"v":1}`, `{"v":2}`} {
		job.Payload = []byte(payload)
		if _, err := s.UpsertJob(t.Context(), c.ID, job, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetNormalized(t.Context(), res.JobID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("after %s: %+v, %v", payload, got, err)
		}
	}
	if err := s.SaveNormalized(t.Context(), 999, 1, "k", want); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("missing job err = %v", err)
	}
}

func TestCareersJobWaitsForDetail(t *testing.T) {
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	add := func(kind store.ATSKind, at time.Time) int64 {
		c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: string(kind), ATSKind: kind, Slug: "acme"})
		if err != nil {
			t.Fatal(err)
		}
		res, err := s.UpsertJob(t.Context(), c.ID, store.FetchedJob{ExternalID: "1", Payload: []byte(`{}`)}, at)
		if err != nil {
			t.Fatal(err)
		}
		return res.JobID
	}
	greenhouse := add(store.Greenhouse, now)
	careers := add("careers", now.Add(time.Hour))

	check := func(want []int64, newest time.Time, queued bool) {
		t.Helper()
		jobs, err := s.ScoringJobs(t.Context(), store.JobFilter{})
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, j := range jobs {
			got = append(got, j.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("listed = %v, want %v", got, want)
		}
		if at, err := s.NewestFirstSeen(t.Context()); err != nil || !at.Equal(newest) {
			t.Errorf("newest = %v, %v, want %v", at, err, newest)
		}
		if added, err := s.EnqueueAssess(t.Context(), careers, 10, now); err != nil || added != queued {
			t.Errorf("careers queued = %t, %v, want %t", added, err, queued)
		}
	}
	check([]int64{greenhouse}, now, false)
	if added, err := s.EnqueueAssess(t.Context(), greenhouse, 10, now); err != nil || !added {
		t.Errorf("greenhouse queued = %t, %v", added, err)
	}
	if err := s.SaveNormalized(t.Context(), careers, 1, "k", store.NormalizedJob{Title: "T"}); err != nil {
		t.Fatal(err)
	}
	// The first save moves the first seen time of the careers Job.
	saved, err := s.GetJob(t.Context(), careers)
	if err != nil {
		t.Fatal(err)
	}
	check([]int64{greenhouse, careers}, saved.FirstSeen, true)
}
