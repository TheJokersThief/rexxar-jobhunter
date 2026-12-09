package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/db"
)

// JobOverrides holds the user's manual decisions about one Job.
type JobOverrides struct {
	Ignored bool
	// WorkMode is "" when the user has not overridden the detected work mode.
	WorkMode          string
	DismissedRedFlags []string
}

// SetJobIgnored hides or shows a Job. It keeps the work mode override.
func (s *Store) SetJobIgnored(ctx context.Context, jobID int64, ignored bool) error {
	return s.updateOverride(ctx, jobID, func(o *db.JobOverride) {
		o.Ignored = 0
		if ignored {
			o.Ignored = 1
		}
	})
}

// SetJobWorkModeOverride sets the work mode, or clears it when mode is "".
// It keeps the ignored flag.
func (s *Store) SetJobWorkModeOverride(ctx context.Context, jobID int64, mode string) error {
	return s.updateOverride(ctx, jobID, func(o *db.JobOverride) { o.WorkMode = mode })
}

// DismissRedFlag records that the user dismissed a red flag. Dismissing the
// same flag again is not an error.
func (s *Store) DismissRedFlag(ctx context.Context, jobID int64, flagID string) error {
	err := s.queries.DismissRedFlag(ctx, db.DismissRedFlagParams{JobID: jobID, FlagID: flagID})
	if err != nil {
		return fmt.Errorf("dismiss red flag: %w", err)
	}
	return nil
}

// UndismissRedFlag shows a dismissed flag again. A flag that was not dismissed
// is not an error.
func (s *Store) UndismissRedFlag(ctx context.Context, jobID int64, flagID string) error {
	_, err := s.conn.ExecContext(ctx,
		`DELETE FROM job_dismissed_red_flags WHERE job_id = ? AND flag_id = ?`, jobID, flagID)
	if err != nil {
		return fmt.Errorf("undismiss red flag: %w", err)
	}
	return nil
}

// GetJobOverrides returns the zero value when the user has set no overrides.
func (s *Store) GetJobOverrides(ctx context.Context, jobID int64) (JobOverrides, error) {
	var out JobOverrides
	row, err := s.queries.GetJobOverride(ctx, jobID)
	switch {
	case err == nil:
		out.Ignored = row.Ignored != 0
		out.WorkMode = row.WorkMode
	case !errors.Is(err, sql.ErrNoRows):
		return JobOverrides{}, fmt.Errorf("get job override: %w", err)
	}
	flags, err := s.queries.ListDismissedRedFlags(ctx, jobID)
	if err != nil {
		return JobOverrides{}, fmt.Errorf("list dismissed red flags: %w", err)
	}
	out.DismissedRedFlags = flags
	return out, nil
}

// updateOverride reads the current override row and writes it back with one
// change, so that one field never resets the other.
func (s *Store) updateOverride(ctx context.Context, jobID int64, change func(*db.JobOverride)) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin override update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := s.queries.WithTx(tx)

	cur, err := q.GetJobOverride(ctx, jobID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("get job override: %w", err)
	}
	cur.JobID = jobID
	change(&cur)
	err = q.UpsertJobOverride(ctx, db.UpsertJobOverrideParams{
		JobID:    jobID,
		Ignored:  cur.Ignored,
		WorkMode: cur.WorkMode,
	})
	if err != nil {
		return fmt.Errorf("upsert job override: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit override update: %w", err)
	}
	return nil
}
