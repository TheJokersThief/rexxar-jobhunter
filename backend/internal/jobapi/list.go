package jobapi

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const appliedBit = 4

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
	set, saved, err := s.ruleSet(ctx, msg)
	if err != nil {
		return nil, err
	}
	all, err := s.ranked(ctx, set, msg)
	if err != nil {
		return nil, err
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
	}
	if start+size < len(all) {
		res.NextPageToken = api.PageToken(int64(start + size))
	}
	for _, j := range jobs {
		out := toProto(j)
		r := byID[j.ID]
		out.Score = int64(r.score)
		out.IsNew = saved.ID != 0 && j.FirstSeen.After(saved.LastViewed)
		for i, m := range r.matches {
			out.Matches = append(out.Matches, matchProto(set.GetRules()[i], m))
		}
		res.Jobs = append(res.Jobs, out)
	}
	return respond(res)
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
	order := msg.GetSort()
	if order == jobv1.JobSort_JOB_SORT_UNSPECIFIED {
		order = jobv1.JobSort_JOB_SORT_SCORE
	}
	key := fmt.Sprintf("%x:%v:%d", sha256.Sum256(content), filter, order)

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
	results, err := rules.Evaluate(set, loaded, now)
	if err != nil {
		return nil, api.Internal(ctx, "score jobs", err)
	}
	sortBy(order, results)

	out := &result{key: key, version: version, made: now, jobs: make([]ranked, len(results))}
	out.cells = len(results) * (len(set.GetRules()) + 1)
	for i, r := range results {
		matches := make([]byte, len(r.Matches))
		for k, m := range r.Matches {
			matches[k] = byte(m.Outcome) //nolint:gosec // There are three outcomes.
			if m.Applied {
				matches[k] |= appliedBit
			}
		}
		out.jobs[i] = ranked{id: r.Job.ID, score: r.Score, matches: matches}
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
