package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Location is one place a Job is offered in. Only Raw is always set.
type Location struct {
	Raw     string
	Country string
	Region  string
	City    string
}

// NormalizedJob holds the Job fields that the normalizer derives from a Snapshot.
type NormalizedJob struct {
	Title       string
	Department  string
	Team        string
	Description string
	// Markup is Description with its headings and lists marked, for display. Its
	// lines are those of Description.
	Markup         string
	Locations      []Location
	SalaryMin      *int64
	SalaryMax      *int64
	SalaryCurrency string
	SalaryPeriod   string
	EmploymentType string
	BoardCreatedAt *time.Time
	BoardUpdatedAt *time.Time
	// Candidates and RedFlags hold what the board and the rules say. Reads of
	// them go through JobCandidates and JobRedFlags.
	Candidates []Candidate
	RedFlags   []RedFlag
}

// GetSnapshot returns one Snapshot, or ErrNotFound.
func (s *Store) GetSnapshot(ctx context.Context, id int64) (Snapshot, error) {
	snap := Snapshot{ID: id}
	var fetched string
	err := s.conn.QueryRowContext(ctx,
		`SELECT job_id, content_hash, payload, fetched_at FROM snapshots WHERE id = ?`, id).
		Scan(&snap.JobID, &snap.Hash, &snap.Payload, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("get snapshot: %w", err)
	}
	if snap.FetchedAt, err = parseTime(fetched); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// NormalizedState returns the normalizer version and input key that produced the
// Job's fields, or ErrNotFound. A Job that was never normalized has version 0.
func (s *Store) NormalizedState(ctx context.Context, jobID int64) (int, string, error) {
	var version int
	var input string
	err := s.conn.QueryRowContext(ctx,
		`SELECT normalizer_version, normalized_input FROM jobs WHERE id = ?`, jobID).
		Scan(&version, &input)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", fmt.Errorf("normalized state: %w", err)
	}
	return version, input, nil
}

// SaveNormalized replaces the normalized fields and locations of a Job in one
// transaction. The first save of a careers Job also moves its first seen time to
// now. It returns ErrNotFound when the Job does not exist.
func (s *Store) SaveNormalized(ctx context.Context, jobID int64, version int, input string, n NormalizedJob) error {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save normalized: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// A careers Job is hidden until its first save. With the time of its Poll, a
	// list that was marked as seen in between would never show it as New. The
	// transaction holds the write lock, so this time follows earlier commits.
	// This must run before the update below changes normalizer_version.
	if _, err := tx.ExecContext(ctx,
		`UPDATE jobs SET first_seen_at = ? WHERE id = ? AND normalizer_version = 0
		   AND company_id IN (SELECT id FROM companies WHERE ats_kind = 'careers')`,
		formatTime(time.Now()), jobID); err != nil {
		return fmt.Errorf("save first seen: %w", err)
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE jobs SET title = ?, department = ?, team = ?, description = ?, description_markup = ?,
		   salary_min = ?, salary_max = ?, salary_currency = ?, salary_period = ?,
		   employment_type = ?, board_created_at = ?, board_updated_at = ?,
		   normalizer_version = ?, normalized_input = ?
		 WHERE id = ?`,
		n.Title, n.Department, n.Team, n.Description, n.Markup,
		n.SalaryMin, n.SalaryMax, n.SalaryCurrency, n.SalaryPeriod,
		n.EmploymentType, nullTime(n.BoardCreatedAt), nullTime(n.BoardUpdatedAt),
		version, input, jobID)
	if err != nil {
		return fmt.Errorf("save normalized: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("save normalized: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM job_locations WHERE job_id = ?`, jobID); err != nil {
		return fmt.Errorf("clear locations: %w", err)
	}
	for i, l := range n.Locations {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO job_locations (job_id, position, raw, country, region, city) VALUES (?, ?, ?, ?, ?, ?)`,
			jobID, i, l.Raw, l.Country, l.Region, l.City); err != nil {
			return fmt.Errorf("save location: %w", err)
		}
	}
	if err := saveCategories(ctx, tx, jobID, n.Candidates, n.RedFlags); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit save normalized: %w", err)
	}
	return nil
}

// GetNormalized returns the normalized fields of a Job, or ErrNotFound.
func (s *Store) GetNormalized(ctx context.Context, jobID int64) (NormalizedJob, error) {
	var n NormalizedJob
	var created, updated sql.NullString
	err := s.conn.QueryRowContext(ctx,
		`SELECT title, department, team, description, description_markup, salary_min, salary_max,
		   salary_currency, salary_period, employment_type, board_created_at, board_updated_at
		 FROM jobs WHERE id = ?`, jobID).
		Scan(&n.Title, &n.Department, &n.Team, &n.Description, &n.Markup, &n.SalaryMin, &n.SalaryMax,
			&n.SalaryCurrency, &n.SalaryPeriod, &n.EmploymentType, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return NormalizedJob{}, ErrNotFound
	}
	if err != nil {
		return NormalizedJob{}, fmt.Errorf("get normalized: %w", err)
	}
	if n.BoardCreatedAt, err = parseNullTime(created); err != nil {
		return NormalizedJob{}, err
	}
	if n.BoardUpdatedAt, err = parseNullTime(updated); err != nil {
		return NormalizedJob{}, err
	}

	rows, err := s.conn.QueryContext(ctx,
		`SELECT raw, country, region, city FROM job_locations WHERE job_id = ? ORDER BY position`, jobID)
	if err != nil {
		return NormalizedJob{}, fmt.Errorf("get locations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var l Location
		if err := rows.Scan(&l.Raw, &l.Country, &l.Region, &l.City); err != nil {
			return NormalizedJob{}, fmt.Errorf("get locations: %w", err)
		}
		n.Locations = append(n.Locations, l)
	}
	if err := rows.Err(); err != nil {
		return NormalizedJob{}, fmt.Errorf("get locations: %w", err)
	}
	return n, nil
}

func nullTime(t *time.Time) sql.NullString {
	if t == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: formatTime(*t), Valid: true}
}

func parseNullTime(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseTime(s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
