package jobapi

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const appliedBit = 4

// newFor says how long a Job is New when no Rule Set is saved.
const newFor = 3 * 24 * time.Hour

func (s *service) ListJobs(
	ctx context.Context,
	req *connect.Request[jobv1.ListJobsRequest],
) (*connect.Response[jobv1.ListJobsResponse], error) {
	msg := req.Msg
	size, err := api.PageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	offset, err := api.ParsePageToken(msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	if _, ok := jobv1.JobSort_name[int32(msg.GetSort())]; !ok {
		return nil, api.Invalid("sort is not known")
	}
	if msg.GetSort() == jobv1.JobSort_JOB_SORT_STARRED && !msg.GetStarredOnly() {
		return nil, api.Invalid("sort by star needs starred_only")
	}
	if msg.GetSort() == jobv1.JobSort_JOB_SORT_APPLIED && !msg.GetAppliedOnly() {
		return nil, api.Invalid("sort by applied needs applied_only")
	}
	set, saved, err := s.ruleSet(ctx, msg)
	if err != nil {
		return nil, err
	}
	now := s.now()
	// Read before the list, so that it covers no Job that the list can miss.
	listed, err := s.listedTime(ctx, now)
	if err != nil {
		return nil, api.Internal(ctx, "list jobs", err)
	}
	all, err := s.ranked(ctx, set, msg)
	if err != nil {
		return nil, err
	}
	isNew, err := s.newJobs(ctx, msg, saved, now)
	if err != nil {
		return nil, api.Internal(ctx, "list jobs", err)
	}
	// An Applied Job is done, so it is not New, in the count or in the Inbox.
	var applied map[int64]time.Time
	if isNew != nil {
		if applied, err = s.db.AppliedTimes(ctx); err != nil {
			return nil, api.Internal(ctx, "list jobs", err)
		}
	}
	var newCount int
	// all is shared with the cache, so the New Jobs go to a slice of their own.
	var unseen []ranked
	for _, r := range all {
		if _, done := applied[r.id]; isNew[r.id] && !done {
			newCount++
			if msg.GetNewOnly() {
				unseen = append(unseen, r)
			}
		}
	}
	if msg.GetNewOnly() {
		all = unseen
	}

	start := int(min(offset, int64(len(all))))
	page := all[start:min(start+size, len(all))]
	ids := make([]int64, len(page))
	byID := make(map[int64]ranked, len(page))
	for i, r := range page {
		ids[i], byID[r.id] = r.id, r
	}
	jobs, err := s.db.JobsByID(ctx, ids)
	if err != nil {
		return nil, api.Internal(ctx, "list jobs", err)
	}

	res := &jobv1.ListJobsResponse{
		TotalCount: int32(len(all)), //nolint:gosec // A database holds far fewer Jobs than an int32 counts.
		RuleSetId:  saved.ID,
		NewCount:   int32(newCount), //nolint:gosec // The same bound as TotalCount.
		ListedTime: timestamppb.New(listed),
	}
	if start+size < len(all) {
		res.NextPageToken = api.PageToken(int64(start + size))
	}
	for _, j := range jobs {
		out := toProto(j)
		r := byID[j.ID]
		out.Score = int64(r.score)
		_, done := applied[j.ID]
		out.IsNew = isNew[j.ID] && !done
		for i, m := range r.matches {
			out.Matches = append(out.Matches, matchProto(set.GetRules()[i], m))
		}
		res.Jobs = append(res.Jobs, out)
	}
	return respond(res)
}

// listedTime returns the time to mark a list as seen with. A Poll stamps its
// Jobs when it starts to write them, so a Job that is not committed yet can have
// a time before now. The newest stored time does not cover such a Job.
func (s *service) listedTime(ctx context.Context, now time.Time) (time.Time, error) {
	newest, err := s.db.NewestFirstSeen(ctx)
	if err != nil || newest.IsZero() || newest.After(now) {
		return now, err
	}
	return newest, nil
}

// newJobs returns the ids of the New Jobs. A definition has none, because it
// was never seen.
func (s *service) newJobs(
	ctx context.Context, msg *jobv1.ListJobsRequest, saved store.StoredRuleSet, now time.Time,
) (map[int64]bool, error) {
	switch {
	case msg.GetDefinition() != nil:
		return nil, nil
	case saved.ID != 0:
		return s.db.JobsSeenAfter(ctx, saved.LastViewed)
	default:
		return s.db.JobsSeenAfter(ctx, now.Add(-newFor))
	}
}

// ruleSet returns the Rule Set of a request. saved is zero unless the Rule Set
// is a saved one.
func (s *service) ruleSet(ctx context.Context, msg *jobv1.ListJobsRequest) (*rulesv1.RuleSet, store.StoredRuleSet, error) {
	var none store.StoredRuleSet
	var saved store.StoredRuleSet
	var err error
	switch choice := msg.GetRuleSet().(type) {
	case *jobv1.ListJobsRequest_Definition:
		set := &rulesv1.RuleSet{Name: "unsaved", SchemaVersion: rules.SchemaVersion, Rules: choice.Definition.GetRules()}
		if err := rules.Validate(set); err != nil {
			return nil, none, api.Invalid(err.Error())
		}
		return set, none, nil
	case *jobv1.ListJobsRequest_RuleSetId:
		if err := api.CheckID("rule_set_id", choice.RuleSetId); err != nil {
			return nil, none, err
		}
		saved, err = s.db.GetRuleSet(ctx, choice.RuleSetId)
		if errors.Is(err, store.ErrNotFound) {
			return nil, none, api.NotFound("no Rule Set has this id")
		}
	default:
		saved, err = s.db.GetDefaultRuleSet(ctx)
		if errors.Is(err, store.ErrNotFound) {
			// No Rules keep every Job, newest first.
			return &rulesv1.RuleSet{Name: "all", SchemaVersion: rules.SchemaVersion}, none, nil
		}
	}
	if err == nil && rules.Validate(saved.RuleSet) != nil {
		err = store.ErrInvalidRuleSet
	}
	// To show Jobs without the Rules would show what the user filtered out.
	if errors.Is(err, store.ErrInvalidRuleSet) {
		return nil, none, ruleSetDoesNotLoad()
	}
	if err != nil {
		return nil, none, api.Internal(ctx, "read rule set", err)
	}
	return saved.RuleSet, saved, nil
}

func ruleSetDoesNotLoad() error {
	return connect.NewError(connect.CodeFailedPrecondition,
		errors.New("the Rule Set does not load, replace or delete it"))
}

// ranked returns the sorted result of a request, from the cache if it has it.
func (s *service) ranked(ctx context.Context, set *rulesv1.RuleSet, msg *jobv1.ListJobsRequest) ([]ranked, error) {
	// The name does not change the result.
	content, err := proto.MarshalOptions{Deterministic: true}.Marshal(&rulesv1.RuleSet{Rules: set.GetRules()})
	if err != nil {
		return nil, api.Internal(ctx, "encode rule set", err)
	}
	filter := store.JobFilter{
		Closed:            msg.GetShowClosed(),
		Ignored:           msg.GetShowIgnored(),
		DisabledCompanies: msg.GetShowDisabledCompanies(),
	}
	// The user chose each Job of the Shortlist and of Applied, so nothing hides one.
	starredOnly, appliedOnly := msg.GetStarredOnly(), msg.GetAppliedOnly()
	if starredOnly || appliedOnly {
		filter = store.JobFilter{Closed: true, Ignored: true, DisabledCompanies: true}
	}
	order := msg.GetSort()
	if order == jobv1.JobSort_JOB_SORT_UNSPECIFIED {
		order = jobv1.JobSort_JOB_SORT_SCORE
	}
	// The mode is in the key, because the same filter can come from two modes.
	mode := "all"
	switch {
	case appliedOnly:
		mode = "applied"
	case starredOnly:
		mode = "starred"
	}
	key := fmt.Sprintf("%x:%v:%d:%s", sha256.Sum256(content), filter, order, mode)

	// The version is read first, so a write during the load makes the result out
	// of date at the next request.
	version, err := s.db.DataVersion(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "list jobs", err)
	}
	now := s.now()
	if jobs, ok := s.cache.get(key, version, now); ok {
		return jobs, nil
	}

	loaded, err := s.db.ScoringJobs(ctx, filter)
	if err != nil {
		return nil, api.Internal(ctx, "list jobs", err)
	}
	if err := s.addSimilarity(ctx, set, filter, loaded); err != nil {
		return nil, api.Internal(ctx, "list jobs", err)
	}
	evaluate := rules.Evaluate
	var stars, applied map[int64]time.Time
	if starredOnly || appliedOnly {
		evaluate = rules.ScoreAll
	}
	if starredOnly || appliedOnly {
		if applied, err = s.db.AppliedTimes(ctx); err != nil {
			return nil, api.Internal(ctx, "list jobs", err)
		}
	}
	switch {
	case appliedOnly:
		loaded = slices.DeleteFunc(loaded, func(j rules.Job) bool {
			_, ok := applied[j.ID]
			return !ok
		})
	case starredOnly:
		// A Job that is Applied leaves the Shortlist.
		if stars, err = s.db.StarTimes(ctx); err != nil {
			return nil, api.Internal(ctx, "list jobs", err)
		}
		loaded = slices.DeleteFunc(loaded, func(j rules.Job) bool {
			_, ok := stars[j.ID]
			_, done := applied[j.ID]
			return !ok || done
		})
	}
	results, err := evaluate(set, loaded, now)
	if err != nil {
		return nil, api.Internal(ctx, "score jobs", err)
	}
	sortBy(order, results)
	if order == jobv1.JobSort_JOB_SORT_APPLIED {
		slices.SortFunc(results, func(a, b rules.Result) int {
			return cmp.Or(applied[b.Job.ID].Compare(applied[a.Job.ID]), cmp.Compare(b.Job.ID, a.Job.ID))
		})
	}
	if order == jobv1.JobSort_JOB_SORT_STARRED {
		slices.SortFunc(results, func(a, b rules.Result) int {
			return cmp.Or(stars[b.Job.ID].Compare(stars[a.Job.ID]), cmp.Compare(b.Job.ID, a.Job.ID))
		})
	}

	out := &result{key: key, version: version, made: now, jobs: make([]ranked, len(results))}
	out.cells = len(results) * (len(set.GetRules()) + 1)
	for i, r := range results {
		out.jobs[i] = ranked{id: r.Job.ID, score: r.Score, matches: pack(r.Matches)}
	}
	s.cache.put(out)
	return out.jobs, nil
}

// sortBy changes the order of results that are already ordered by Score.
func sortBy(order jobv1.JobSort, results []rules.Result) {
	newest := func(a, b rules.Result) int {
		return cmp.Or(b.Job.AgeBasis.Compare(a.Job.AgeBasis), cmp.Compare(b.Job.ID, a.Job.ID))
	}
	switch order {
	case jobv1.JobSort_JOB_SORT_AGE:
		slices.SortFunc(results, newest)
	case jobv1.JobSort_JOB_SORT_TITLE:
		slices.SortFunc(results, func(a, b rules.Result) int {
			return cmp.Or(strings.Compare(strings.ToLower(a.Job.Title), strings.ToLower(b.Job.Title)), newest(a, b))
		})
	}
}

// pack keeps one byte of each match: the outcome, and the applied bit.
func pack(matches []rules.Match) []byte {
	out := make([]byte, len(matches))
	for i, m := range matches {
		out[i] = byte(m.Outcome) //nolint:gosec // There are three outcomes.
		if m.Applied {
			out[i] |= appliedBit
		}
	}
	return out
}

var outcomes = map[rules.Outcome]jobv1.RuleOutcome{
	rules.NotMatched: jobv1.RuleOutcome_RULE_OUTCOME_NOT_MATCHED,
	rules.Matched:    jobv1.RuleOutcome_RULE_OUTCOME_MATCHED,
	rules.Unknown:    jobv1.RuleOutcome_RULE_OUTCOME_UNKNOWN,
}

func matchProto(rule *rulesv1.Rule, packed byte) *jobv1.RuleMatch {
	m := &jobv1.RuleMatch{Outcome: outcomes[rules.Outcome(packed&^appliedBit)], Applied: packed&appliedBit != 0}
	if m.Applied && rule.GetKind() == rulesv1.RuleKind_RULE_KIND_WEIGHT {
		m.Points = rule.GetWeight()
	}
	return m
}
