package normalize

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/categorise"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Version is the version of the normalization rules. Raise it when they or the
// lists of package categorise change, so that Jobs are normalized again.
const Version = 5

// Normalizer handles "normalize" work items.
type Normalizer struct {
	Store *store.Store

	// Items for one Job can run on two workers at once. Without the lock, a run
	// that read an older Snapshot or no detail can save after a run that read the
	// newer data, and replace it.
	mu sync.Mutex
}

// QueueStale queues the Jobs that an older Version normalized, and returns how
// many it queued. companyID 0 means all Companies. It is safe to run again.
func QueueStale(ctx context.Context, s *store.Store, companyID int64, now time.Time) (int, error) {
	return s.QueueStaleNormalize(ctx, Version, companyID, now)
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

	ctx, op := telemetry.Start(ctx, "normalize", "rexxar.normalize.duration", []attribute.KeyValue{
		attribute.Bool("rexxar.normalize.detail", detail.Payload != nil),
	})
	job, ready, err := n.fields(ctx, snap, detail.Payload)
	op.Done(ctx, err)
	if err != nil || !ready {
		return err
	}
	return n.Store.SaveNormalized(ctx, snap.JobID, Version, input, job)
}

// fields applies the rules of the board system that the Snapshot came from. It
// says false when the Job has nothing to save yet.
func (n *Normalizer) fields(ctx context.Context, snap store.Snapshot, detail []byte) (store.NormalizedJob, bool, error) {
	job, err := n.Store.GetJob(ctx, snap.JobID)
	if err != nil {
		return store.NormalizedJob{}, false, err
	}
	company, err := n.Store.GetCompany(ctx, job.CompanyID)
	if err != nil {
		return store.NormalizedJob{}, false, err
	}
	var out store.NormalizedJob
	switch company.ATSKind {
	case store.Greenhouse:
		out, err = Greenhouse(snap.Payload, detail)
	case store.SmartRecruiters:
		out, err = SmartRecruiters(snap.Payload, detail)
	case store.Careers:
		// The sitemap gives only a title. A Job saved from that alone would be
		// assessed without its text.
		if detail == nil {
			return store.NormalizedJob{}, false, nil
		}
		out, err = Careers(snap.Payload, detail)
	default:
		out, err = fromPayload(company.ATSKind, snap.Payload)
	}
	if err != nil {
		return store.NormalizedJob{}, false, err
	}
	categorize(&out)
	return out, true, nil
}

// fromPayload reads the fields of a Snapshot payload alone.
func fromPayload(kind store.ATSKind, payload []byte) (store.NormalizedJob, error) {
	switch kind {
	case store.Greenhouse:
		return Greenhouse(payload, nil)
	case store.Lever:
		return Lever(payload)
	case store.Ashby:
		return Ashby(payload)
	case store.Personio:
		return Personio(payload)
	case store.Workable:
		return Workable(payload)
	case store.SmartRecruiters:
		return SmartRecruiters(payload, nil)
	case store.Teamtailor:
		return Teamtailor(payload)
	case store.Careers:
		return Careers(payload, nil)
	}
	return store.NormalizedJob{}, fmt.Errorf("no normalizer for kind %s", kind)
}

// categorize adds the values that do not depend on the board system.
func categorize(n *store.NormalizedJob) {
	// Only a board states the employment type.
	if n.EmploymentType != "unknown" {
		n.Candidates = append(n.Candidates, store.Candidate{Dimension: "employment_type", Source: "ats", Value: n.EmploymentType})
	}
	locations := make([]string, len(n.Locations))
	for i, l := range n.Locations {
		locations[i] = l.Raw
	}
	if mode := categorise.WorkMode(n.Title, locations, n.Description); mode != "" {
		n.Candidates = append(n.Candidates, store.Candidate{Dimension: "work_mode", Source: "keyword", Value: mode})
	}
	n.RedFlags = categorise.RedFlags(n.Title, n.Description, n.SalaryMin != nil)
}

// workModeCandidate turns the workplace type of a board into a candidate. Any
// other text, such as "unspecified", states nothing.
func workModeCandidate(workplaceType string) []store.Candidate {
	mode := strings.ReplaceAll(strings.ToLower(workplaceType), "-", "")
	switch mode {
	case "onsite", "hybrid", "remote":
		return []store.Candidate{{Dimension: "work_mode", Source: "ats", Value: mode}}
	}
	return nil
}
