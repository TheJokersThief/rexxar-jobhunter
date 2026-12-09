package normalize

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Version is the version of the normalization rules. Raise it when they change,
// so that Jobs are normalized again.
const Version = 1

// Normalizer handles "normalize" work items.
type Normalizer struct {
	Store *store.Store

	// Items for one Job can run on two workers at once. Without the lock, a run
	// that read an older Snapshot or no detail can save after a run that read the
	// newer data, and replace it.
	mu sync.Mutex
}

// Handle normalizes the Job of one Snapshot. It skips a stale Snapshot, and a
// Job that already has the result of the same input and Version.
func (n *Normalizer) Handle(ctx context.Context, item store.WorkItem) error {
	var pl struct {
		SnapshotID int64 `json:"snapshot_id"`
	}
	if err := json.Unmarshal([]byte(item.Payload), &pl); err != nil {
		return fmt.Errorf("normalize payload: %w", err)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	err := n.normalize(ctx, pl.SnapshotID)
	// A Snapshot or Job that is gone leaves nothing to retry.
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

func (n *Normalizer) normalize(ctx context.Context, snapshotID int64) error {
	snap, err := n.Store.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return err
	}
	latest, err := n.Store.LatestSnapshot(ctx, snap.JobID)
	if err != nil {
		return err
	}
	if latest.ID != snap.ID {
		return nil
	}

	detail, err := n.Store.GetJobDetail(ctx, snap.JobID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	input := fmt.Sprintf("%d:%s", snap.ID, detail.SourceUpdatedAt)
	// The source time can be empty, so it does not show that a detail arrived.
	if detail.Payload != nil {
		input += ":detail"
	}
	version, have, err := n.Store.NormalizedState(ctx, snap.JobID)
	if err != nil {
		return err
	}
	if version == Version && have == input {
		return nil
	}

	job, err := n.fields(ctx, snap, detail.Payload)
	if err != nil {
		return err
	}
	return n.Store.SaveNormalized(ctx, snap.JobID, Version, input, job)
}

// fields applies the rules of the board system that the Snapshot came from.
func (n *Normalizer) fields(ctx context.Context, snap store.Snapshot, detail []byte) (store.NormalizedJob, error) {
	job, err := n.Store.GetJob(ctx, snap.JobID)
	if err != nil {
		return store.NormalizedJob{}, err
	}
	company, err := n.Store.GetCompany(ctx, job.CompanyID)
	if err != nil {
		return store.NormalizedJob{}, err
	}
	switch company.ATSKind {
	case store.Greenhouse:
		return Greenhouse(snap.Payload, detail)
	case store.Lever:
		return Lever(snap.Payload)
	case store.Ashby:
		return Ashby(snap.Payload)
	}
	return store.NormalizedJob{}, fmt.Errorf("no normalizer for kind %s", company.ATSKind)
}
