package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/db"
)

// WorkItem is a unit of queued work.
type WorkItem struct {
	ID          int64
	Kind        string
	Payload     string
	Attempts    int64
	MaxAttempts int64
	LastError   string
	CreatedAt   time.Time
}

func workItemFromRow(r db.WorkItem) WorkItem {
	// The time is for display, so a bad one reads as zero.
	created, _ := parseTime(r.CreatedAt)
	return WorkItem{
		CreatedAt:   created,
		ID:          r.ID,
		Kind:        r.Kind,
		Payload:     r.Payload,
		Attempts:    r.Attempts,
		MaxAttempts: r.MaxAttempts,
		LastError:   r.LastError,
	}
}

// Enqueue adds a work item. It returns 0 and no error when an item with the same
// non-empty dedupeKey already exists. An empty dedupeKey disables deduplication.
func (s *Store) Enqueue(ctx context.Context, kind, payload, dedupeKey string, runAfter, now time.Time) (int64, error) {
	key := sql.NullString{String: dedupeKey, Valid: dedupeKey != ""}
	// The generated query reports only rows affected, so the insert runs here to
	// read the new row id from the same statement result.
	res, err := s.conn.ExecContext(ctx,
		`INSERT INTO work_items (kind, payload, run_after, dedupe_key, created_at)
		 VALUES (?, ?, ?, ?, ?) ON CONFLICT (dedupe_key) DO NOTHING`,
		kind, payload, formatTime(runAfter), key, formatTime(now))
	if err != nil {
		return 0, fmt.Errorf("enqueue work item: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("enqueue work item: %w", err)
	}
	if n == 0 {
		return 0, nil
	}
	s.links.remember(ctx, kind, payload)
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("enqueue work item: %w", err)
	}
	return id, nil
}

// ReviveDeadWorkItem puts the dead item of a dedupe key back in the queue with
// its attempts reset, if it failed no later than deadBefore. It returns the id of
// the item, or 0 when there is no such item.
func (s *Store) ReviveDeadWorkItem(ctx context.Context, dedupeKey string, runAfter, deadBefore time.Time) (int64, error) {
	// The run_after of a dead item is not before its last failure.
	var id int64
	err := s.conn.QueryRowContext(ctx,
		`UPDATE work_items SET status = 'queued', attempts = 0, run_after = ?, lease_expires_at = NULL
		 WHERE dedupe_key = ? AND status = 'dead' AND run_after <= ?
		 RETURNING id`,
		formatTime(runAfter), dedupeKey, formatTime(deadBefore)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("revive work item: %w", err)
	}
	return id, nil
}

// HastenWorkItem makes the queued item of a dedupe key due at runAfter, if it
// would run later. It reports whether it changed an item.
func (s *Store) HastenWorkItem(ctx context.Context, dedupeKey string, runAfter time.Time) (bool, error) {
	n, err := s.queries.HastenWorkItem(ctx, db.HastenWorkItemParams{
		RunAfter:  formatTime(runAfter),
		DedupeKey: sql.NullString{String: dedupeKey, Valid: true},
	})
	if err != nil {
		return false, fmt.Errorf("hasten work item: %w", err)
	}
	return n > 0, nil
}

// ClaimWorkItem leases the next due item of one of the kinds. It returns
// ErrNotFound when nothing is due.
func (s *Store) ClaimWorkItem(ctx context.Context, kinds []string, now time.Time, lease time.Duration) (WorkItem, error) {
	if len(kinds) == 0 {
		return WorkItem{}, ErrNotFound
	}
	row, err := s.queries.ClaimWorkItem(ctx, db.ClaimWorkItemParams{
		LeaseExpiresAt: sql.NullString{String: formatTime(now.Add(lease)), Valid: true},
		Kinds:          kinds,
		// Plain ? placeholders: a named arg used twice becomes ?N, which an
		// expanded IN slice shifts onto the wrong value.
		RunAfter:         formatTime(now),
		LeaseExpiresAt_2: sql.NullString{String: formatTime(now), Valid: true},
	})
	if errors.Is(err, sql.ErrNoRows) {
		return WorkItem{}, ErrNotFound
	}
	if err != nil {
		return WorkItem{}, fmt.Errorf("claim work item: %w", err)
	}
	return workItemFromRow(row), nil
}

// CompleteWorkItem marks the item done and frees its dedupe key. It returns
// ErrNotFound when the id is unknown.
func (s *Store) CompleteWorkItem(ctx context.Context, id int64) error {
	n, err := s.queries.CompleteWorkItem(ctx, id)
	if err != nil {
		return fmt.Errorf("complete work item: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// FailWorkItem records an error for a leased item. The item returns to the queue
// at retryAt, or becomes dead when it has used all its attempts. It returns
// ErrNotFound when the item is not leased.
func (s *Store) FailWorkItem(ctx context.Context, id int64, lastError string, retryAt time.Time) (bool, error) {
	n, err := s.queries.FailWorkItem(ctx, db.FailWorkItemParams{
		LastError: lastError,
		RunAfter:  formatTime(retryAt),
		ID:        id,
	})
	if err != nil {
		return false, fmt.Errorf("fail work item: %w", err)
	}
	if n == 0 {
		return false, ErrNotFound
	}
	row, err := s.queries.GetWorkItem(ctx, id)
	if err != nil {
		return false, fmt.Errorf("fail work item: %w", err)
	}
	return row.Status == "dead", nil
}

// ListDeadWorkItems returns the dead items ordered by id.
func (s *Store) ListDeadWorkItems(ctx context.Context) ([]WorkItem, error) {
	rows, err := s.queries.ListDeadWorkItems(ctx)
	if err != nil {
		return nil, fmt.Errorf("list dead work items: %w", err)
	}
	out := make([]WorkItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, workItemFromRow(r))
	}
	return out, nil
}

// RetryWorkItem puts a dead item back in the queue with its attempts reset. It
// returns ErrNotFound when the item is not dead.
func (s *Store) RetryWorkItem(ctx context.Context, id int64, now time.Time) error {
	n, err := s.queries.RetryWorkItem(ctx, db.RetryWorkItemParams{RunAfter: formatTime(now), ID: id})
	if err != nil {
		return fmt.Errorf("retry work item: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListCompaniesDue returns the enabled companies that are due for a poll at now.
func (s *Store) ListCompaniesDue(ctx context.Context, now time.Time, defaultInterval time.Duration) ([]Company, error) {
	rows, err := s.queries.ListCompaniesDue(ctx, db.ListCompaniesDueParams{
		Now:                    formatTime(now),
		DefaultIntervalSeconds: int64(defaultInterval / time.Second),
	})
	if err != nil {
		return nil, fmt.Errorf("list companies due: %w", err)
	}
	out := make([]Company, 0, len(rows))
	for _, r := range rows {
		out = append(out, companyFromRow(r))
	}
	return out, nil
}
