package poll

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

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
		slog.Warn("poll: company not found", "company_id", pl.CompanyID)
		return nil
	}
	if err != nil {
		return err
	}
	if !company.Enabled {
		return nil
	}
	now := p.Now()
	postings, err := p.ATS.Jobs(ctx, string(company.ATSKind), company.Slug)
	if err != nil {
		if recErr := p.Store.RecordPoll(ctx, company.ID, now, 0, err.Error()); recErr != nil {
			slog.Error("poll: record failure", "company_id", company.ID, "err", recErr)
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
	// Only Greenhouse needs a request for each Job. The others send all of it in
	// the list.
	detail := company.ATSKind == store.Greenhouse
	if _, err := p.Store.ApplyPoll(ctx, company.ID, jobs, now, true, detail); err != nil {
		return err
	}
	return p.Store.RecordPoll(ctx, company.ID, now, len(postings), "")
}
