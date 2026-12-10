package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// embedJob makes a database with one Open Job that has text.
func embedJob(t *testing.T) (*Store, time.Time) {
	t.Helper()
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	c, err := s.CreateCompany(t.Context(), NewCompany{Name: "acme", ATSKind: Greenhouse, Slug: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	job, err := s.UpsertJob(t.Context(), c.ID, FetchedJob{ExternalID: "1", Payload: []byte(`{}`)}, now)
	if err != nil {
		t.Fatal(err)
	}
	err = s.SaveNormalized(t.Context(), job.JobID, 1, "in",
		NormalizedJob{Title: "Engineer", EmploymentType: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	return s, now
}

func queueEmbeds(t *testing.T, s *Store, now time.Time, want int) {
	t.Helper()
	n, err := s.QueueEmbeds(t.Context(), "m", now)
	if err != nil || n != want {
		t.Fatalf("queued = %d, %v, want %d", n, err, want)
	}
}

// kill fails the one embed item until it is dead.
func kill(t *testing.T, s *Store, now time.Time) {
	t.Helper()
	for dead := false; !dead; {
		item, err := s.ClaimWorkItem(t.Context(), []string{EmbedKind}, now, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if dead, err = s.FailWorkItem(t.Context(), item.ID, "no", now); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeadEmbedIsTriedAgainAfterADay(t *testing.T) {
	s, now := embedJob(t)
	queueEmbeds(t, s, now, 1)
	queueEmbeds(t, s, now, 0)
	kill(t, s, now)
	queueEmbeds(t, s, now.Add(time.Hour), 0)
	later := now.Add(embedRevival + time.Hour)
	queueEmbeds(t, s, later, 1)
	// All the attempts are there again.
	item, err := s.ClaimWorkItem(t.Context(), []string{EmbedKind}, later, time.Minute)
	if err != nil || item.Attempts != 1 {
		t.Fatalf("item = %+v, %v", item, err)
	}
}

func TestDropEmbeds(t *testing.T) {
	s, now := embedJob(t)
	if _, err := s.Enqueue(t.Context(), "poll", `{}`, "poll:1", now, now); err != nil {
		t.Fatal(err)
	}
	// The other items of the fixture stay.
	before, err := s.QueueStats(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, die := range []bool{false, true} {
		queueEmbeds(t, s, now, 1)
		if die {
			kill(t, s, now)
		}
		if err := s.DropEmbeds(t.Context()); err != nil {
			t.Fatal(err)
		}
		stats, err := s.QueueStats(t.Context())
		if err != nil || stats.Depth != before.Depth || stats.Dead != 0 {
			t.Fatalf("dead %v: stats = %+v, %v, want %+v", die, stats, err, before)
		}
	}
	if _, err := s.ClaimWorkItem(t.Context(), []string{EmbedKind}, now, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Errorf("claim = %v", err)
	}
	queueEmbeds(t, s, now, 1)
}

func TestEmbeddingsMigrationBacksUpAnExistingDatabase(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.provider.DownTo(ctx, 7); err != nil {
		t.Fatalf("down: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var from int64
	s, err = OpenWithBackup(ctx, path, func(_ context.Context, version int64, _ func(context.Context, string) error) error {
		from = version
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if from != 7 {
		t.Errorf("backup of version %d, want 7", from)
	}
}
