package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// SetCompanyPollInterval overrides how often the company is polled. It returns
// ErrNotFound when the id is unknown.
func (s *Store) SetCompanyPollInterval(ctx context.Context, companyID int64, d time.Duration) error {
	res, err := s.conn.ExecContext(ctx,
		`UPDATE companies SET poll_interval_seconds = ? WHERE id = ?`, int64(d/time.Second), companyID)
	if err != nil {
		return fmt.Errorf("set company poll interval: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set company poll interval: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordPoll stores the result of one poll. An empty pollErr means success. A
// failed poll keeps the last success time and job count. It returns ErrNotFound
// when the company is unknown.
func (s *Store) RecordPoll(ctx context.Context, companyID int64, at time.Time, jobCount int, pollErr string) error {
	var exists int
	err := s.conn.QueryRowContext(ctx, `SELECT 1 FROM companies WHERE id = ?`, companyID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("record poll: %w", err)
	}
	ts := formatTime(at)
	if pollErr == "" {
		_, err = s.conn.ExecContext(ctx,
			`INSERT INTO company_poll_status
			   (company_id, last_poll_at, last_success_at, last_error, consecutive_failures, last_job_count)
			 VALUES (?, ?, ?, '', 0, ?)
			 ON CONFLICT (company_id) DO UPDATE SET
			   last_poll_at = excluded.last_poll_at,
			   last_success_at = excluded.last_success_at,
			   last_error = '',
			   consecutive_failures = 0,
			   last_job_count = excluded.last_job_count`,
			companyID, ts, ts, jobCount)
	} else {
		_, err = s.conn.ExecContext(ctx,
			`INSERT INTO company_poll_status (company_id, last_poll_at, last_error, consecutive_failures)
			 VALUES (?, ?, ?, 1)
			 ON CONFLICT (company_id) DO UPDATE SET
			   last_poll_at = excluded.last_poll_at,
			   last_error = excluded.last_error,
			   consecutive_failures = consecutive_failures + 1`,
			companyID, ts, pollErr)
	}
	if err != nil {
		return fmt.Errorf("record poll: %w", err)
	}
	return nil
}
