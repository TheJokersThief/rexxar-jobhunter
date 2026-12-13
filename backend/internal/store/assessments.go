package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// AssessKind is the kind of the work item that assesses one Job.
const AssessKind = "assess"

// Assessment is what an LLM said about one Job.
type Assessment struct {
	JobID int64
	// Failed says that the last run failed, for the reason in Error. The result
	// fields are then of the run before it, and empty when there was none.
	Failed bool
	Error  string

	Fit        string
	Rationale  string
	WorkMode   string
	Confidence float64
	// Model is the model that gave the answer.
	Model        string
	Fingerprint  string
	InputTokens  int64
	OutputTokens int64
	AssessedAt   time.Time
}

// FailedAssessment names a Job whose last Assessment failed.
type FailedAssessment struct {
	JobID       int64
	Title       string
	CompanyName string
	Error       string
}

// Usage counts the tokens of all calls.
type Usage struct {
	InputTokens  int64
	OutputTokens int64
}

// Goals returns the Goals document, or "" when the user wrote none.
func (s *Store) Goals(ctx context.Context) (string, error) {
	var goals string
	err := s.conn.QueryRowContext(ctx, `SELECT goals FROM assessment_goals`).Scan(&goals)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read goals: %w", err)
	}
	return goals, nil
}

// SetGoals replaces the Goals document.
func (s *Store) SetGoals(ctx context.Context, goals string) error {
	if _, err := s.conn.ExecContext(ctx,
		`INSERT INTO assessment_goals (id, goals) VALUES (1, ?)
		 ON CONFLICT (id) DO UPDATE SET goals = excluded.goals`, goals); err != nil {
		return fmt.Errorf("save goals: %w", err)
	}
	return nil
}

// SaveAssessment replaces the Assessment of a Job, with its llm Red Flags and
// work mode. A work mode of "unknown" stores no value.
func (s *Store) SaveAssessment(ctx context.Context, a Assessment, flags []RedFlag) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save assessment: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO assessments (job_id, fit, rationale, work_mode, confidence, model,
		   fingerprint, input_tokens, output_tokens, assessed_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.JobID, a.Fit, a.Rationale, a.WorkMode, a.Confidence, a.Model,
		a.Fingerprint, a.InputTokens, a.OutputTokens, formatTime(a.AssessedAt)); err != nil {
		return fmt.Errorf("save assessment: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM job_attributes WHERE job_id = ? AND source = 'llm'`, a.JobID); err != nil {
		return fmt.Errorf("clear llm values: %w", err)
	}
	if a.WorkMode != "unknown" {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO job_attributes (job_id, dimension, source, value, confidence) VALUES (?, 'work_mode', 'llm', ?, ?)`,
			a.JobID, a.WorkMode, a.Confidence); err != nil {
			return fmt.Errorf("save llm work mode: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM job_red_flags WHERE job_id = ? AND source = 'llm'`, a.JobID); err != nil {
		return fmt.Errorf("clear llm red flags: %w", err)
	}
	for _, f := range flags {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO job_red_flags (job_id, flag_id, source, severity, reason, evidence)
			 VALUES (?, ?, 'llm', ?, ?, ?)`,
			a.JobID, f.ID, f.Severity, f.Reason, f.Evidence); err != nil {
			return fmt.Errorf("save llm red flag: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit save assessment: %w", err)
	}
	return nil
}

// SaveFailedAssessment records why the last run failed. It keeps an earlier
// result.
func (s *Store) SaveFailedAssessment(ctx context.Context, jobID int64, reason string, now time.Time) error {
	if _, err := s.conn.ExecContext(ctx,
		`INSERT INTO assessments (job_id, failed, error, assessed_at) VALUES (?, 1, ?, ?)
		 ON CONFLICT (job_id) DO UPDATE SET failed = 1, error = excluded.error`,
		jobID, reason, formatTime(now)); err != nil {
		return fmt.Errorf("save failed assessment: %w", err)
	}
	return nil
}

// GetAssessment returns the Assessment of a Job, or ErrNotFound.
func (s *Store) GetAssessment(ctx context.Context, jobID int64) (Assessment, error) {
	a := Assessment{JobID: jobID}
	var at string
	err := s.conn.QueryRowContext(ctx,
		`SELECT failed, error, fit, rationale, work_mode, confidence, model, fingerprint,
		   input_tokens, output_tokens, assessed_at FROM assessments WHERE job_id = ?`, jobID).
		Scan(&a.Failed, &a.Error, &a.Fit, &a.Rationale, &a.WorkMode, &a.Confidence, &a.Model,
			&a.Fingerprint, &a.InputTokens, &a.OutputTokens, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Assessment{}, ErrNotFound
	}
	if err != nil {
		return Assessment{}, fmt.Errorf("get assessment: %w", err)
	}
	if a.AssessedAt, err = parseTime(at); err != nil {
		return Assessment{}, err
	}
	return a, nil
}

// FailedAssessments returns at most limit Jobs whose last run failed.
func (s *Store) FailedAssessments(ctx context.Context, limit int) ([]FailedAssessment, error) {
	var out []FailedAssessment
	err := s.each(ctx, `SELECT a.job_id, j.title, c.name, a.error FROM assessments a
		JOIN jobs j ON j.id = a.job_id JOIN companies c ON c.id = j.company_id
		WHERE a.failed = 1 ORDER BY a.job_id DESC LIMIT ?`, []any{limit}, func(rows *sql.Rows) error {
		var f FailedAssessment
		if err := rows.Scan(&f.JobID, &f.Title, &f.CompanyName, &f.Error); err != nil {
			return err
		}
		out = append(out, f)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed assessments: %w", err)
	}
	return out, nil
}

// AddAssessmentUsage adds the tokens of one call to the running total.
func (s *Store) AddAssessmentUsage(ctx context.Context, u Usage) error {
	if _, err := s.conn.ExecContext(ctx,
		`INSERT INTO assessment_usage (id, input_tokens, output_tokens) VALUES (1, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET input_tokens = input_tokens + excluded.input_tokens,
		   output_tokens = output_tokens + excluded.output_tokens`,
		u.InputTokens, u.OutputTokens); err != nil {
		return fmt.Errorf("add assessment usage: %w", err)
	}
	return nil
}

// AssessmentUsage returns the running total.
func (s *Store) AssessmentUsage(ctx context.Context) (Usage, error) {
	var u Usage
	err := s.conn.QueryRowContext(ctx, `SELECT input_tokens, output_tokens FROM assessment_usage`).
		Scan(&u.InputTokens, &u.OutputTokens)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Usage{}, fmt.Errorf("assessment usage: %w", err)
	}
	return u, nil
}

// EnqueueAssess queues the Assessment of a Job, unless limit or more of them
// wait or run. A dead item of the Job is put back. It reports whether it queued.
// A Job that has no detail yet is not queued.
// One statement does the count and the insert, so that two calls at once cannot
// pass the limit.
func (s *Store) EnqueueAssess(ctx context.Context, jobID int64, limit int, now time.Time) (bool, error) {
	at := formatTime(now)
	res, err := s.conn.ExecContext(ctx,
		`INSERT INTO work_items (kind, payload, run_after, dedupe_key, created_at)
		 SELECT ?1, json_object('job_id', ?2), ?3, 'assess:' || ?2, ?3
		 WHERE (SELECT COUNT(*) FROM work_items WHERE kind = ?1 AND status IN ('queued', 'leased')) < ?4
		   AND NOT EXISTS (SELECT 1 FROM jobs j JOIN companies c ON c.id = j.company_id
		     WHERE j.id = ?2 AND NOT `+hasDetail+`)
		 ON CONFLICT (dedupe_key) DO UPDATE SET status = 'queued', attempts = 0,
		   run_after = excluded.run_after, lease_expires_at = NULL
		 WHERE work_items.status = 'dead'`,
		AssessKind, jobID, at, limit)
	if err != nil {
		return false, fmt.Errorf("queue assessment: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("queue assessment: %w", err)
	}
	if n > 0 {
		// The payload is as json_object writes it.
		s.links.remember(ctx, AssessKind, fmt.Sprintf(`{"job_id":%d}`, jobID))
	}
	return n > 0, nil
}

// AssessQueued reports whether the Assessment of a Job waits or runs.
func (s *Store) AssessQueued(ctx context.Context, jobID int64) (bool, error) {
	var queued bool
	err := s.conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM work_items WHERE dedupe_key = 'assess:' || ? AND status IN ('queued', 'leased'))`,
		jobID).Scan(&queued)
	if err != nil {
		return false, fmt.Errorf("assess queued: %w", err)
	}
	return queued, nil
}

// AssessWaiting returns the number of Assessments that wait or run.
func (s *Store) AssessWaiting(ctx context.Context) (int, error) {
	var n int
	err := s.conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM work_items WHERE kind = ? AND status IN ('queued', 'leased')`, AssessKind).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("assess waiting: %w", err)
	}
	return n, nil
}

// DropAssesses removes the items that nothing runs while assessment is off.
// Without this, a later start would spend money on old requests.
func (s *Store) DropAssesses(ctx context.Context) error {
	if _, err := s.conn.ExecContext(ctx,
		`DELETE FROM work_items WHERE kind = ? AND status <> 'done'`, AssessKind); err != nil {
		return fmt.Errorf("drop assesses: %w", err)
	}
	return nil
}
