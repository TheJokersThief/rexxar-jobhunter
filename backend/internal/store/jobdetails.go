package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// JobDetail is the per-job payload fetched once for a changed Snapshot.
type JobDetail struct {
	JobID           int64
	SourceUpdatedAt string
	Payload         []byte
	FetchedAt       time.Time
}

// SaveJobDetail stores the detail for a Job. A second save replaces the first.
func (s *Store) SaveJobDetail(ctx context.Context, jobID int64, sourceUpdatedAt string, payload []byte, now time.Time) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO job_details (job_id, source_updated_at, payload, fetched_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT (job_id) DO UPDATE SET
		   source_updated_at = excluded.source_updated_at,
		   payload = excluded.payload,
		   fetched_at = excluded.fetched_at`,
		jobID, sourceUpdatedAt, payload, formatTime(now))
	if err != nil {
		return fmt.Errorf("save job detail: %w", err)
	}
	return nil
}

// GetJobDetail returns the stored detail, or ErrNotFound when there is none.
func (s *Store) GetJobDetail(ctx context.Context, jobID int64) (JobDetail, error) {
	d := JobDetail{JobID: jobID}
	var fetched string
	err := s.conn.QueryRowContext(ctx,
		`SELECT source_updated_at, payload, fetched_at FROM job_details WHERE job_id = ?`, jobID).
		Scan(&d.SourceUpdatedAt, &d.Payload, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return JobDetail{}, ErrNotFound
	}
	if err != nil {
		return JobDetail{}, fmt.Errorf("get job detail: %w", err)
	}
	if d.FetchedAt, err = parseTime(fetched); err != nil {
		return JobDetail{}, err
	}
	return d, nil
}
