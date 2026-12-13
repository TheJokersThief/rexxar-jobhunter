package poll

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel/attribute"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const (
	// emptyGuardError is recorded when an empty board is not trusted yet.
	emptyGuardError = "empty result from a board with open jobs"
	// emptyGuardMinOpen is the number of Open Jobs from which an empty list is
	// doubted once.
	emptyGuardMinOpen = 5
)

// HandlePoll fetches one Company's board and applies the result. A failed or
// suspicious Poll is recorded and closes nothing.
func (p *Poller) HandlePoll(ctx context.Context, item store.WorkItem) error {
	var pl companyPayload
	if err := json.Unmarshal([]byte(item.Payload), &pl); err != nil {
		return fmt.Errorf("poll payload: %w", err)
	}
	company, err := p.Store.GetCompany(ctx, pl.CompanyID)
	if errors.Is(err, store.ErrNotFound) {
		slog.WarnContext(ctx, "poll: company not found", "company_id", pl.CompanyID)
		return nil
	}
	if err != nil {
		return err
	}
	if !company.Enabled {
		return nil
	}
	now := p.Now()
	boardCtx, op := telemetry.Start(ctx, "poll board", "rexxar.poll.duration", boardAttributes(company))
	postings, err := p.ATS.Jobs(boardCtx, string(company.ATSKind), company.Slug)
	op.SetAttributes(attribute.Int("rexxar.poll.postings", len(postings)))
	op.Done(boardCtx, err)
	if err != nil {
		if recErr := p.Store.RecordPoll(ctx, company.ID, now, 0, err.Error()); recErr != nil {
			slog.ErrorContext(ctx, "poll: record failure", "company_id", company.ID, "err", recErr)
		}
		var rl *ats.RateLimitedError
		if errors.As(err, &rl) {
			return &queue.RetryAfterError{After: rl.After, Err: err}
		}
		return err
	}

	if len(postings) == 0 {
		info, err := p.Store.PollInfo(ctx, company.ID)
		if err != nil {
			return err
		}
		if info.OpenJobs >= emptyGuardMinOpen && info.LastError != emptyGuardError {
			return p.Store.RecordPoll(ctx, company.ID, now, 0, emptyGuardError)
		}
	}

	jobs := make([]store.FetchedJob, len(postings))
	for i, po := range postings {
		jobs[i] = store.FetchedJob{ExternalID: po.ExternalID, URL: po.URL, Payload: po.Payload}
	}
	// A Job counts as first seen when it can be shown. The time from before the
	// request would hide the New badge of a Job that arrived while the user
	// marked a Rule Set as seen.
	now = p.Now()
	detail := ats.NeedsDetail(string(company.ATSKind))
	if _, err := p.Store.ApplyPoll(ctx, company.ID, jobs, now, true, detail); err != nil {
		return err
	}
	// A careers Job stays hidden without its detail, and the sitemap rarely
	// changes, so no new Snapshot would queue it again.
	if company.ATSKind == store.Careers {
		if err := p.Store.ReviveDetails(ctx, company.ID, ats.ErrBlocked.Error(), ats.ErrIncomplete.Error(), now); err != nil {
			return err
		}
	}
	return p.Store.RecordPoll(ctx, company.ID, now, len(postings), "")
}

// boardAttributes name a board. The Companies bound the number of values.
func boardAttributes(c store.Company) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("rexxar.ats", string(c.ATSKind)),
		attribute.String("rexxar.company.slug", c.Slug),
	}
}
