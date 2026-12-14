package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/db"
)

// PollResult says what ApplyPoll changed.
type PollResult struct {
	Results []UpsertResult
	Closed  int
}

// ApplyPoll upserts every job of one Poll in a single transaction. When
// closeMissing is true it then closes the Company's Open Jobs that are not in
// jobs. When queueDetail is true it queues a detail work item for each new
// Snapshot and each reopened Job. On any error nothing is written.
func (s *Store) ApplyPoll(ctx context.Context, companyID int64, jobs []FetchedJob, now time.Time, closeMissing bool, queueDetail bool) (PollResult, error) {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return PollResult{}, fmt.Errorf("begin apply poll: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := s.queries.WithTx(tx)
	nowText := formatTime(now)

	out := PollResult{Results: make([]UpsertResult, 0, len(jobs))}
	seen := make([]string, 0, len(jobs))
	for _, j := range jobs {
		res, err := upsertJobTx(ctx, q, companyID, j, nowText)
		if err != nil {
			return PollResult{}, fmt.Errorf("apply poll job %q: %w", j.ExternalID, err)
		}
		out.Results = append(out.Results, res)
		seen = append(seen, j.ExternalID)
	}

	// The queue runs items in the order they were added. A detail item waits for
	// the board, so all of them go after the normalize items, which give each Job
	// its title at once.
	for _, res := range out.Results {
		if queueDetail && (res.NewSnapshot || res.Reopened) {
			// Raw SQL on the tx, like Enqueue, so the item commits with the poll.
			payload := fmt.Sprintf(`{"job_id":%d,"snapshot_id":%d}`, res.JobID, res.SnapshotID)
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO work_items (kind, payload, run_after, dedupe_key, created_at)
				 VALUES ('detail', ?, ?, ?, ?) ON CONFLICT (dedupe_key) DO NOTHING`,
				payload,
				nowText, fmt.Sprintf("detail:%d", res.SnapshotID), nowText); err != nil {
				return PollResult{}, fmt.Errorf("queue detail: %w", err)
			}
			s.links.remember(ctx, "detail", payload)
		}
	}

	if closeMissing {
		if len(seen) == 0 {
			// An empty list makes the query's NOT IN match nothing; no real id is NUL.
			seen = []string{"\x00"}
		}
		n, err := q.CloseJobsNotSeen(ctx, db.CloseJobsNotSeenParams{
			ClosedAt:  sql.NullString{String: nowText, Valid: true},
			CompanyID: companyID,
			Seen:      seen,
		})
		if err != nil {
			return PollResult{}, fmt.Errorf("close missing jobs: %w", err)
		}
		out.Closed = int(n)
	}

	for _, res := range out.Results {
		if res.NewSnapshot {
			s.links.remember(ctx, "normalize", fmt.Sprintf(`{"snapshot_id":%d}`, res.SnapshotID))
		}
	}

	if err := tx.Commit(); err != nil {
		return PollResult{}, fmt.Errorf("commit apply poll: %w", err)
	}
	return out, nil
}
