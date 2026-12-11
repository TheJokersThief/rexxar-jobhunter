package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// ScheduleConfig configures a Scheduler.
type ScheduleConfig struct {
	// DefaultInterval applies to Companies without their own poll interval.
	DefaultInterval time.Duration
	// Jitter spreads run times: run_after = now + Jitter*Rand().
	Jitter time.Duration
	// Rand returns a value in [0,1).
	Rand func() float64
	Now  func() time.Time
}

// Scheduler queues a poll work item for each Company that is due.
type Scheduler struct {
	s   *store.Store
	cfg ScheduleConfig
}

// NewScheduler returns a Scheduler. A nil Now defaults to time.Now and a nil Rand to zero jitter.
func NewScheduler(s *store.Store, cfg ScheduleConfig) *Scheduler {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Rand == nil {
		cfg.Rand = func() float64 { return 0 }
	}
	return &Scheduler{s: s, cfg: cfg}
}

// Tick queues one poll item for each due Company and returns how many were new.
// A Company that already has an open poll item is skipped by its dedupe key.
func (sc *Scheduler) Tick(ctx context.Context) (int, error) {
	now := sc.cfg.Now()
	due, err := sc.s.ListCompaniesDue(ctx, now, sc.cfg.DefaultInterval)
	if err != nil {
		return 0, err
	}
	if len(due) > 0 {
		var op *telemetry.Operation
		// The Polls that this queues link to this span.
		ctx, op = telemetry.Start(ctx, "schedule polls", "", nil)
		defer op.End()
	}
	queued := 0
	for _, c := range due {
		runAfter := now.Add(time.Duration(float64(sc.cfg.Jitter) * sc.cfg.Rand()))
		interval := sc.cfg.DefaultInterval
		if c.PollIntervalSeconds > 0 {
			interval = time.Duration(c.PollIntervalSeconds) * time.Second
		}
		// A dead item waits one interval, also when the failure recorded no Poll.
		id, err := enqueuePoll(ctx, sc.s, c.ID, runAfter, now, now.Add(-interval))
		if err != nil {
			return queued, err
		}
		if id != 0 {
			queued++
		}
	}
	return queued, nil
}

// EnqueuePoll queues the poll item of one Company, and revives a dead one. It
// returns 0 and no error when the Company already has an open one.
func EnqueuePoll(ctx context.Context, s *store.Store, companyID int64, runAfter, now time.Time) (int64, error) {
	return enqueuePoll(ctx, s, companyID, runAfter, now, now)
}

// PollNow makes the poll item of one Company due at runAfter. It adds one,
// revives a dead one, or brings a queued one forward. It reports false when the
// open item already runs that soon, or is leased.
func PollNow(ctx context.Context, s *store.Store, companyID int64, runAfter, now time.Time) (bool, error) {
	// The run_after of a dead item can be its next retry time, which is still to
	// come. The user does not wait for it.
	id, err := enqueuePoll(ctx, s, companyID, runAfter, now, now.AddDate(1, 0, 0))
	if err != nil || id != 0 {
		return id != 0, err
	}
	return s.HastenWorkItem(ctx, pollKey(companyID), runAfter)
}

func pollKey(companyID int64) string { return fmt.Sprintf("poll:%d", companyID) }

func enqueuePoll(ctx context.Context, s *store.Store, companyID int64, runAfter, now, deadBefore time.Time) (int64, error) {
	key := pollKey(companyID)
	id, err := s.Enqueue(ctx, "poll", fmt.Sprintf(`{"company_id":%d}`, companyID), key, runAfter, now)
	if err != nil || id != 0 {
		return id, err
	}
	return s.ReviveDeadWorkItem(ctx, key, runAfter, deadBefore)
}
