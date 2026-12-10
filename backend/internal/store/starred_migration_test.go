package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStarredAtMigrationKeepsOldStars(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.provider.DownTo(ctx, 9); err != nil {
		t.Fatalf("down: %v", err)
	}
	for _, query := range []string{
		`INSERT INTO companies (id, name, ats_kind, slug, created_at) VALUES (1, 'acme', 'greenhouse', 'acme', '2026-01-01T00:00:00Z')`,
		`INSERT INTO jobs (id, company_id, external_id, url, first_seen_at, last_seen_at, state, content_changed_at)
		 VALUES (1, 1, 'a', 'u', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 'open', '2026-01-01T00:00:00Z')`,
		`INSERT INTO job_stars (job_id) VALUES (1)`,
	} {
		if _, err := s.conn.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	if err := s.SetJobStarred(ctx, 1, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	stars, err := s.StarTimes(ctx)
	if at, ok := stars[1]; err != nil || !ok || !at.IsZero() {
		t.Errorf("stars = %v, %v", stars, err)
	}
}
