package poll

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

type detailPayload struct {
	JobID      int64 `json:"job_id"`
	SnapshotID int64 `json:"snapshot_id"`
}

// HandleDetail fetches the per-job detail once for each changed Snapshot. It
// skips a stale Snapshot, a closed Job, a detail that is already current and a job
// that the board no longer serves.
func (p *Poller) HandleDetail(ctx context.Context, item store.WorkItem) error {
	var pl detailPayload
	if err := json.Unmarshal([]byte(item.Payload), &pl); err != nil {
		return fmt.Errorf("detail payload: %w", err)
	}
	snap, err := p.Store.LatestSnapshot(ctx, pl.JobID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if snap.ID != pl.SnapshotID {
		return nil
	}
	job, err := p.Store.GetJob(ctx, pl.JobID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	// A reopened Job queues its detail again.
	if job.State == "closed" {
		return nil
	}
	company, err := p.Store.GetCompany(ctx, job.CompanyID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !ats.NeedsDetail(string(company.ATSKind)) {
		return fmt.Errorf("no fetcher for kind %s", company.ATSKind)
	}

	// The detail is current while its source is the same. Only Greenhouse says
	// when a Job changed, so the others use the content of the Snapshot.
	source := snap.Hash
	if company.ATSKind == store.Greenhouse {
		var src struct {
			UpdatedAt string `json:"updated_at"`
		}
		if err := json.Unmarshal(snap.Payload, &src); err != nil {
			return fmt.Errorf("detail snapshot payload: %w", err)
		}
		source = src.UpdatedAt
	}
	have, err := p.Store.GetJobDetail(ctx, pl.JobID)
	if err == nil && have.SourceUpdatedAt == source {
		// A retry after a failed Enqueue ends here.
		return p.queueNormalize(ctx, pl.SnapshotID)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}

	boardCtx, op := telemetry.Start(ctx, "poll detail", "rexxar.poll.detail.duration", boardAttributes(company))
	data, err := p.ATS.Detail(boardCtx, string(company.ATSKind), company.Slug, job.ExternalID)
	op.Done(boardCtx, err)
	if errors.Is(err, ats.ErrNotFound) {
		slog.InfoContext(ctx, "detail: job gone from board", "job_id", pl.JobID, "external_id", job.ExternalID)
		return nil
	}
	var rl *ats.RateLimitedError
	if errors.As(err, &rl) {
		return &queue.RetryAfterError{After: rl.After, Err: err}
	}
	if err != nil {
		return err
	}
	if err := p.Store.SaveJobDetail(ctx, pl.JobID, source, data, p.Now()); err != nil {
		return err
	}
	return p.queueNormalize(ctx, pl.SnapshotID)
}

// queueNormalize makes the normalizer run again, because the detail can arrive
// after the first run and carries the salary.
func (p *Poller) queueNormalize(ctx context.Context, snapshotID int64) error {
	now := p.Now()
	_, err := p.Store.Enqueue(ctx, "normalize", fmt.Sprintf(`{"snapshot_id":%d}`, snapshotID),
		fmt.Sprintf("normalize-detail:%d", snapshotID), now, now)
	return err
}
