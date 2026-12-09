package store_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func newPollCompany(t *testing.T, s *store.Store) int64 {
	t.Helper()
	c, err := s.CreateCompany(t.Context(), store.NewCompany{Name: "Stripe", ATSKind: store.Greenhouse, Slug: "stripe"})
	if err != nil {
		t.Fatalf("CreateCompany: %v", err)
	}
	return c.ID
}

func isDue(t *testing.T, s *store.Store, id int64, now time.Time, def time.Duration) bool {
	t.Helper()
	got, err := s.ListCompaniesDue(t.Context(), now, def)
	if err != nil {
		t.Fatalf("ListCompaniesDue: %v", err)
	}
	for _, c := range got {
		if c.ID == id {
			return true
		}
	}
	return false
}

func TestRecordPollMakesDueLater(t *testing.T) {
	s := openTestStore(t)
	id := newPollCompany(t, s)
	if err := s.RecordPoll(t.Context(), id, t0, 12, ""); err != nil {
		t.Fatal(err)
	}
	if isDue(t, s, id, t0.Add(time.Minute), 6*time.Hour) {
		t.Error("due after 1m, want not due")
	}
	if !isDue(t, s, id, t0.Add(7*time.Hour), 6*time.Hour) {
		t.Error("not due after 7h, want due")
	}
}

func TestRecordPollFailureKeepsSuccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	id := newPollCompany(t, s)
	if err := s.RecordPoll(t.Context(), id, t0, 12, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPoll(t.Context(), id, t0.Add(time.Hour), 0, "boom"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPoll(t.Context(), id, t0.Add(2*time.Hour), 0, "boom2"); err != nil {
		t.Fatal(err)
	}
	var lastPoll, lastSuccess, lastErr string
	var failures, count int
	err = conn.QueryRowContext(t.Context(),
		`SELECT last_poll_at, last_success_at, last_error, consecutive_failures, last_job_count
		 FROM company_poll_status WHERE company_id = ?`, id).Scan(&lastPoll, &lastSuccess, &lastErr, &failures, &count)
	if err != nil {
		t.Fatal(err)
	}
	if lastPoll != "2026-01-01T02:00:00Z" || lastSuccess != "2026-01-01T00:00:00Z" || lastErr != "boom2" || failures != 2 || count != 12 {
		t.Errorf("status = %s %s %q %d %d", lastPoll, lastSuccess, lastErr, failures, count)
	}
	if err := s.RecordPoll(t.Context(), id, t0.Add(3*time.Hour), 5, ""); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(t.Context(), `SELECT last_error, consecutive_failures FROM company_poll_status WHERE company_id = ?`, id).Scan(&lastErr, &failures); err != nil {
		t.Fatal(err)
	}
	if lastErr != "" || failures != 0 {
		t.Errorf("after success: %q %d", lastErr, failures)
	}
}

func TestIntervalOverride(t *testing.T) {
	s := openTestStore(t)
	id := newPollCompany(t, s)
	if err := s.SetCompanyPollInterval(t.Context(), id, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPoll(t.Context(), id, t0, 1, ""); err != nil {
		t.Fatal(err)
	}
	if !isDue(t, s, id, t0.Add(2*time.Minute), 6*time.Hour) {
		t.Error("not due at 2m with a 1m interval")
	}
}

func TestPollMissingCompany(t *testing.T) {
	s := openTestStore(t)
	if err := s.RecordPoll(t.Context(), 99, t0, 1, ""); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("RecordPoll = %v, want ErrNotFound", err)
	}
	if err := s.SetCompanyPollInterval(t.Context(), 99, time.Minute); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SetCompanyPollInterval = %v, want ErrNotFound", err)
	}
}
