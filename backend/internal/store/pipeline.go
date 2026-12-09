package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// QueueStats sums up the work queue and the Polls.
type QueueStats struct {
	// Depth counts the items that wait or run.
	Depth int64
	Dead  int64
	// LastPoll is nil before the first Poll.
	LastPoll *time.Time
}

// QueueStats returns the counts of the queue and the time of the last Poll.
func (s *Store) QueueStats(ctx context.Context) (QueueStats, error) {
	var out QueueStats
	var last sql.NullString
	err := s.conn.QueryRowContext(ctx,
		`SELECT
		   (SELECT COUNT(*) FROM work_items WHERE status IN ('queued', 'leased')),
		   (SELECT COUNT(*) FROM work_items WHERE status = 'dead'),
		   (SELECT MAX(last_poll_at) FROM company_poll_status)`).
		Scan(&out.Depth, &out.Dead, &last)
	if err != nil {
		return QueueStats{}, fmt.Errorf("queue stats: %w", err)
	}
	if out.LastPoll, err = parseNullTime(last); err != nil {
		return QueueStats{}, err
	}
	return out, nil
}

// DeadWorkItemsAfter returns at most limit dead items with an id above after,
// ordered by id.
func (s *Store) DeadWorkItemsAfter(ctx context.Context, after int64, limit int) ([]WorkItem, error) {
	var out []WorkItem
	err := s.each(ctx,
		`SELECT id, kind, payload, attempts, max_attempts, last_error, created_at FROM work_items
		 WHERE status = 'dead' AND id > ? ORDER BY id LIMIT ?`,
		[]any{after, limit}, func(rows *sql.Rows) error {
			var w WorkItem
			var created string
			if err := rows.Scan(&w.ID, &w.Kind, &w.Payload, &w.Attempts, &w.MaxAttempts, &w.LastError, &created); err != nil {
				return err
			}
			var err error
			if w.CreatedAt, err = parseTime(created); err != nil {
				return err
			}
			out = append(out, w)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("dead work items: %w", err)
	}
	return out, nil
}

// PollStatus says how the Polls of a Company went.
type PollStatus struct {
	LastPoll *time.Time
	// LastSuccess is nil when no Poll succeeded.
	LastSuccess         *time.Time
	LastError           string
	ConsecutiveFailures int
	LastJobCount        int
}

// PollStatuses returns the status of each Company that was polled, by Company
// id.
func (s *Store) PollStatuses(ctx context.Context) (map[int64]PollStatus, error) {
	out := map[int64]PollStatus{}
	err := s.each(ctx,
		`SELECT company_id, last_poll_at, last_success_at, last_error, consecutive_failures, last_job_count
		 FROM company_poll_status`,
		nil, func(rows *sql.Rows) error {
			var id int64
			var p PollStatus
			var last, success sql.NullString
			if err := rows.Scan(&id, &last, &success, &p.LastError, &p.ConsecutiveFailures, &p.LastJobCount); err != nil {
				return err
			}
			var err error
			if p.LastPoll, err = parseNullTime(last); err != nil {
				return err
			}
			if p.LastSuccess, err = parseNullTime(success); err != nil {
				return err
			}
			out[id] = p
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("poll statuses: %w", err)
	}
	return out, nil
}

// JobSnapshots returns the newest limit Snapshots of a Job, oldest first.
func (s *Store) JobSnapshots(ctx context.Context, jobID int64, limit int) ([]Snapshot, error) {
	var out []Snapshot
	err := s.each(ctx,
		`SELECT id, content_hash, payload, fetched_at FROM (
		   SELECT * FROM snapshots WHERE job_id = ? ORDER BY id DESC LIMIT ?
		 ) ORDER BY id`,
		[]any{jobID, limit}, func(rows *sql.Rows) error {
			snap := Snapshot{JobID: jobID}
			var fetched string
			if err := rows.Scan(&snap.ID, &snap.Hash, &snap.Payload, &fetched); err != nil {
				return err
			}
			var err error
			if snap.FetchedAt, err = parseTime(fetched); err != nil {
				return err
			}
			out = append(out, snap)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("job snapshots: %w", err)
	}
	return out, nil
}
