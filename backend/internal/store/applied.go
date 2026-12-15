package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// SetJobApplied marks a Job as applied, or removes the mark. Marking a Job
// removes its star in the same transaction, so the Job leaves the Shortlist.
// Removing the mark does not bring the star back. A Job that is already
// applied keeps the time of its mark.
func (s *Store) SetJobApplied(ctx context.Context, jobID int64, applied bool, at time.Time) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set job applied: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if applied {
		if _, err := tx.ExecContext(ctx, `DELETE FROM job_stars WHERE job_id = ?`, jobID); err != nil {
			return fmt.Errorf("set job applied: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO job_applied (job_id, applied_at) VALUES (?, ?) ON CONFLICT (job_id) DO NOTHING`,
			jobID, formatTime(at)); err != nil {
			return fmt.Errorf("set job applied: %w", err)
		}
	} else if _, err := tx.ExecContext(ctx, `DELETE FROM job_applied WHERE job_id = ?`, jobID); err != nil {
		return fmt.Errorf("set job applied: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("set job applied: %w", err)
	}
	return nil
}

// AppliedTimes returns the applied Jobs, each with the time of its mark. The
// time is zero for a mark that has none.
func (s *Store) AppliedTimes(ctx context.Context) (map[int64]time.Time, error) {
	out := map[int64]time.Time{}
	err := s.each(ctx, `SELECT job_id, applied_at FROM job_applied`, nil, func(rows *sql.Rows) error {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			return err
		}
		var t time.Time
		if at != "" {
			var err error
			if t, err = parseTime(at); err != nil {
				return err
			}
		}
		out[id] = t
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("applied times: %w", err)
	}
	return out, nil
}
