package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/db"
)

// FetchedJob is one posting as an ATS adapter returned it.
type FetchedJob struct {
	ExternalID string
	URL        string
	Payload    []byte
}

// UpsertResult says what UpsertJob changed.
type UpsertResult struct {
	JobID       int64
	Created     bool
	Reopened    bool
	NewSnapshot bool
	SnapshotID  int64
}

// Job is a posting that the store tracks.
type Job struct {
	ID               int64
	CompanyID        int64
	ExternalID       string
	URL              string
	State            string
	FirstSeen        time.Time
	LastSeen         time.Time
	ClosedAt         *time.Time
	ContentChangedAt time.Time
}

// Snapshot is a fetched payload of a Job that differed from the Snapshot before
// it.
type Snapshot struct {
	ID        int64
	JobID     int64
	Hash      string
	Payload   []byte
	FetchedAt time.Time
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse stored time %q: %w", s, err)
	}
	return t, nil
}

// UpsertJob records that a Job was seen. It stores a Snapshot and queues a
// normalize work item only when the payload differs from the latest Snapshot of
// the Job. All of it happens in one transaction.
func (s *Store) UpsertJob(ctx context.Context, companyID int64, j FetchedJob, now time.Time) (UpsertResult, error) {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return UpsertResult{}, fmt.Errorf("begin upsert job: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := upsertJobTx(ctx, s.queries.WithTx(tx), companyID, j, formatTime(now))
	if err != nil {
		return UpsertResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return UpsertResult{}, fmt.Errorf("commit upsert job: %w", err)
	}
	return res, nil
}

// upsertJobTx does the work of UpsertJob on a transaction the caller owns.
func upsertJobTx(ctx context.Context, q *db.Queries, companyID int64, j FetchedJob, nowText string) (UpsertResult, error) {
	var res UpsertResult
	job, err := q.GetJobByExternalID(ctx, db.GetJobByExternalIDParams{CompanyID: companyID, ExternalID: j.ExternalID})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		job, err = q.InsertJob(ctx, db.InsertJobParams{
			CompanyID: companyID, ExternalID: j.ExternalID, Url: j.URL, SeenAt: nowText,
		})
		if err != nil {
			return res, fmt.Errorf("insert job: %w", err)
		}
		res.Created = true
	case err != nil:
		return res, fmt.Errorf("find job: %w", err)
	default:
		res.Reopened = job.State == "closed"
		if _, err := q.MarkJobSeen(ctx, db.MarkJobSeenParams{LastSeenAt: nowText, ID: job.ID}); err != nil {
			return res, fmt.Errorf("mark job seen: %w", err)
		}
	}
	res.JobID = job.ID

	sum := sha256.Sum256(j.Payload)
	inserted, err := q.InsertSnapshot(ctx, db.InsertSnapshotParams{
		JobID: job.ID, ContentHash: hex.EncodeToString(sum[:]), Payload: j.Payload, FetchedAt: nowText,
	})
	if err != nil {
		return res, fmt.Errorf("insert snapshot: %w", err)
	}
	if inserted > 0 {
		snap, err := q.GetLatestSnapshot(ctx, job.ID)
		if err != nil {
			return res, fmt.Errorf("read new snapshot: %w", err)
		}
		if _, err := q.UpdateJobContentChanged(ctx, db.UpdateJobContentChangedParams{
			ContentChangedAt: nowText, Url: j.URL, ID: job.ID,
			BoardCreatedAt: job.BoardCreatedAt, BoardUpdatedAt: job.BoardUpdatedAt,
		}); err != nil {
			return res, fmt.Errorf("update job content: %w", err)
		}
		if _, err := q.InsertWorkItem(ctx, db.InsertWorkItemParams{
			Kind:      "normalize",
			Payload:   fmt.Sprintf(`{"snapshot_id":%d}`, snap.ID),
			RunAfter:  nowText,
			DedupeKey: sql.NullString{String: fmt.Sprintf("normalize:%d", snap.ID), Valid: true},
			CreatedAt: nowText,
		}); err != nil {
			return res, fmt.Errorf("queue normalize: %w", err)
		}
		res.NewSnapshot = true
		res.SnapshotID = snap.ID
	} else if res.Reopened {
		snap, err := q.GetLatestSnapshot(ctx, job.ID)
		if err != nil {
			return res, fmt.Errorf("read latest snapshot: %w", err)
		}
		res.SnapshotID = snap.ID
	}

	return res, nil
}

// CloseMissingJobs closes the open Jobs of a Company whose external id is not
// in seen, and returns how many it closed.
func (s *Store) CloseMissingJobs(ctx context.Context, companyID int64, seen []string, now time.Time) (int, error) {
	if len(seen) == 0 {
		// An empty list makes the query's NOT IN match nothing; no real id is NUL.
		seen = []string{"\x00"}
	}
	n, err := s.queries.CloseJobsNotSeen(ctx, db.CloseJobsNotSeenParams{
		ClosedAt:  sql.NullString{String: formatTime(now), Valid: true},
		CompanyID: companyID,
		Seen:      seen,
	})
	if err != nil {
		return 0, fmt.Errorf("close missing jobs: %w", err)
	}
	return int(n), nil
}

// GetJob returns a Job, or ErrNotFound.
func (s *Store) GetJob(ctx context.Context, id int64) (Job, error) {
	row, err := s.queries.GetJob(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, fmt.Errorf("get job: %w", err)
	}
	job := Job{ID: row.ID, CompanyID: row.CompanyID, ExternalID: row.ExternalID, URL: row.Url, State: row.State}
	if job.FirstSeen, err = parseTime(row.FirstSeenAt); err != nil {
		return Job{}, err
	}
	if job.LastSeen, err = parseTime(row.LastSeenAt); err != nil {
		return Job{}, err
	}
	if job.ContentChangedAt, err = parseTime(row.ContentChangedAt); err != nil {
		return Job{}, err
	}
	if row.ClosedAt.Valid {
		closed, err := parseTime(row.ClosedAt.String)
		if err != nil {
			return Job{}, err
		}
		job.ClosedAt = &closed
	}
	return job, nil
}

// LatestSnapshot returns the newest Snapshot of a Job, or ErrNotFound.
func (s *Store) LatestSnapshot(ctx context.Context, jobID int64) (Snapshot, error) {
	row, err := s.queries.GetLatestSnapshot(ctx, jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("get latest snapshot: %w", err)
	}
	fetched, err := parseTime(row.FetchedAt)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{ID: row.ID, JobID: row.JobID, Hash: row.ContentHash, Payload: row.Payload, FetchedAt: fetched}, nil
}
