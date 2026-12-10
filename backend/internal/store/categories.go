package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Candidate is the value that one source gives for a dimension of a Job. A read
// picks the winner: the user's override, then the source that is trusted most.
type Candidate struct {
	Dimension string
	Source    string // "ats", "keyword" or "llm"
	Value     string
}

// RedFlag is a warning on a Job, with the text that raised it.
type RedFlag struct {
	ID       string
	Severity string // "info", "warn" or "high"
	Reason   string
	Evidence string
	// Source is "rule" or "llm". Reads set it.
	Source string
}

// saveCategories replaces what the board and the rules say. It keeps the values
// of the llm source and never touches the user's overrides.
func saveCategories(ctx context.Context, tx *sql.Tx, jobID int64, candidates []Candidate, flags []RedFlag) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM job_attributes WHERE job_id = ? AND source IN ('ats', 'keyword')`, jobID); err != nil {
		return fmt.Errorf("clear candidates: %w", err)
	}
	for _, c := range candidates {
		// An llm value that the caller passes replaces the stored one.
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO job_attributes (job_id, dimension, source, value) VALUES (?, ?, ?, ?)`,
			jobID, c.Dimension, c.Source, c.Value); err != nil {
			return fmt.Errorf("save candidate: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM job_red_flags WHERE job_id = ? AND source = 'rule'`, jobID); err != nil {
		return fmt.Errorf("clear red flags: %w", err)
	}
	for _, f := range flags {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO job_red_flags (job_id, flag_id, source, severity, reason, evidence) VALUES (?, ?, 'rule', ?, ?, ?)`,
			jobID, f.ID, f.Severity, f.Reason, f.Evidence); err != nil {
			return fmt.Errorf("save red flag: %w", err)
		}
	}
	return nil
}

// JobCandidates returns every stored candidate value of a Job, by dimension and
// then the most trusted source first.
func (s *Store) JobCandidates(ctx context.Context, jobID int64) ([]Candidate, error) {
	rows, err := s.conn.QueryContext(ctx,
		`SELECT a.dimension, a.source, a.value FROM job_attributes a WHERE a.job_id = ?
		 ORDER BY a.dimension, `+sourceRank, jobID)
	if err != nil {
		return nil, fmt.Errorf("job candidates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Candidate
	for rows.Next() {
		var c Candidate
		if err := rows.Scan(&c.Dimension, &c.Source, &c.Value); err != nil {
			return nil, fmt.Errorf("job candidates: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("job candidates: %w", err)
	}
	return out, nil
}

// JobRedFlags returns every stored Red Flag of a Job by id, dismissed or not.
func (s *Store) JobRedFlags(ctx context.Context, jobID int64) ([]RedFlag, error) {
	flags, err := s.redFlags(ctx, `WHERE f.job_id = ? ORDER BY f.flag_id, f.source`, jobID)
	return flags[jobID], err
}

// shownRedFlags returns the Red Flags that the user did not dismiss, the most
// severe first.
func (s *Store) shownRedFlags(ctx context.Context, jobIDs []int64) (map[int64][]RedFlag, error) {
	if len(jobIDs) == 0 {
		return nil, nil
	}
	args := make([]any, len(jobIDs))
	for i, id := range jobIDs {
		args[i] = id
	}
	return s.redFlags(ctx, `WHERE f.job_id IN (?`+strings.Repeat(", ?", len(jobIDs)-1)+`)
		AND NOT EXISTS (SELECT 1 FROM job_dismissed_red_flags d WHERE d.job_id = f.job_id AND d.flag_id = f.flag_id)
		ORDER BY CASE f.severity WHEN 'high' THEN 0 WHEN 'warn' THEN 1 ELSE 2 END, f.flag_id, f.source`, args...)
}

func (s *Store) redFlags(ctx context.Context, where string, args ...any) (map[int64][]RedFlag, error) {
	// where is one of the constant clauses above, and its values are arguments.
	rows, err := s.conn.QueryContext(ctx,
		`SELECT f.job_id, f.flag_id, f.severity, f.reason, f.evidence, f.source FROM job_red_flags f `+where, args...) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("red flags: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]RedFlag{}
	for rows.Next() {
		var jobID int64
		var f RedFlag
		if err := rows.Scan(&jobID, &f.ID, &f.Severity, &f.Reason, &f.Evidence, &f.Source); err != nil {
			return nil, fmt.Errorf("red flags: %w", err)
		}
		out[jobID] = append(out[jobID], f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("red flags: %w", err)
	}
	return out, nil
}

// QueueStaleNormalize queues a normalize item for the latest Snapshot of each
// Job whose fields come from an older normalizer version, and returns how many
// it queued. companyID 0 means all Companies. A Snapshot that already has an
// item waiting is not queued again, and a dead item is put back in the queue.
func (s *Store) QueueStaleNormalize(ctx context.Context, version int, companyID int64, now time.Time) (int, error) {
	at := formatTime(now)
	// The dedupe key is the one that UpsertJob uses.
	res, err := s.conn.ExecContext(ctx,
		`INSERT INTO work_items (kind, payload, run_after, dedupe_key, created_at)
		 SELECT 'normalize', json_object('snapshot_id', s.id, 'version', ?1), ?2, 'normalize:' || s.id, ?2
		 FROM jobs j
		 JOIN snapshots s ON s.id = (SELECT MAX(id) FROM snapshots WHERE job_id = j.id)
		 WHERE j.normalizer_version < ?1 AND (?3 = 0 OR j.company_id = ?3)
		 ON CONFLICT (dedupe_key) DO UPDATE
		   SET status = 'queued', attempts = 0, run_after = excluded.run_after, payload = excluded.payload
		   WHERE status = 'dead'`,
		version, at, companyID)
	if err != nil {
		return 0, fmt.Errorf("queue stale normalize: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("queue stale normalize: %w", err)
	}
	return int(n), nil
}
