package jobapi

import (
	"cmp"
	"context"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/cluster"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const maxSnapshots = 50

func (s *service) GetJob(
	ctx context.Context,
	req *connect.Request[jobv1.GetJobRequest],
) (*connect.Response[jobv1.GetJobResponse], error) {
	id := req.Msg.GetId()
	if err := s.checkJob(ctx, id); err != nil {
		return nil, err
	}
	ruleSetID := req.Msg.GetRuleSetId()
	if ruleSetID != 0 {
		if err := api.CheckID("rule_set_id", ruleSetID); err != nil {
			return nil, err
		}
	}
	res, err := s.detail(ctx, id)
	if err != nil {
		return nil, api.Internal(ctx, "get job", err)
	}
	if err := s.explain(ctx, res, ruleSetID); err != nil {
		return nil, err
	}
	return respond(res)
}

func (s *service) detail(ctx context.Context, id int64) (*jobv1.GetJobResponse, error) {
	jobs, err := s.db.JobsByID(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, store.ErrNotFound
	}
	job := jobs[0]
	normalized, err := s.db.GetNormalized(ctx, id)
	if err != nil {
		return nil, err
	}
	company, err := s.db.GetCompany(ctx, job.CompanyID)
	if err != nil {
		return nil, err
	}
	postings, err := s.db.CompanyDescriptions(ctx, job.CompanyID)
	if err != nil {
		return nil, err
	}
	categories, err := s.categories(ctx, job, company)
	if err != nil {
		return nil, err
	}
	flags, err := s.flags(ctx, id)
	if err != nil {
		return nil, err
	}
	history, err := s.history(ctx, id, company.ATSKind)
	if err != nil {
		return nil, err
	}
	return &jobv1.GetJobResponse{
		Job:         toProto(job),
		Description: cmp.Or(normalized.Markup, normalized.Description),
		IntroLines:  cluster.IntroLines(normalized.Description, postings),
		Categories:  categories,
		RedFlags:    flags,
		Snapshots:   history,
	}, nil
}

// explain adds the Score of the Job, with what each Rule of the Rule Set
// found. Zero is the default Rule Set.
func (s *service) explain(ctx context.Context, res *jobv1.GetJobResponse, ruleSetID int64) error {
	msg := &jobv1.ListJobsRequest{}
	if ruleSetID != 0 {
		msg.RuleSet = &jobv1.ListJobsRequest_RuleSetId{RuleSetId: ruleSetID}
	}
	set, saved, err := s.ruleSet(ctx, msg)
	// A Rule Set that is gone or broken must not hide the Job.
	if code := connect.CodeOf(err); err != nil && (code == connect.CodeNotFound || code == connect.CodeFailedPrecondition) {
		return nil
	}
	if err != nil || saved.ID == 0 {
		return err
	}
	filter := store.JobFilter{Closed: true, Ignored: true, DisabledCompanies: true, ID: res.GetJob().GetId()}
	jobs, err := s.db.ScoringJobs(ctx, filter)
	if err != nil {
		return api.Internal(ctx, "get job", err)
	}
	if err := s.addSimilarity(ctx, set, filter, jobs); err != nil {
		return api.Internal(ctx, "get job", err)
	}
	results, err := rules.ScoreAll(set, jobs, s.now())
	if err != nil {
		return api.Internal(ctx, "get job", err)
	}
	res.RuleSetId, res.Rules = saved.ID, set.GetRules()
	for _, r := range results {
		res.Job.Score = int64(r.Score)
		for i, m := range pack(r.Matches) {
			res.Job.Matches = append(res.Job.Matches, matchProto(set.GetRules()[i], m))
		}
	}
	return nil
}

// categories gives the effective value of each dimension and where it is from.
func (s *service) categories(ctx context.Context, job store.ListedJob, company store.Company) ([]*jobv1.Category, error) {
	candidates, err := s.db.JobCandidates(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	overrides, err := s.db.GetJobOverrides(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	// The candidates of a dimension come with the most trusted first.
	best := func(dimension string) (value, source string) {
		for _, c := range candidates {
			if c.Dimension == dimension {
				return c.Value, c.Source
			}
		}
		return "unknown", ""
	}
	workMode := &jobv1.Category{Dimension: rulesv1.CategoryDimension_CATEGORY_DIMENSION_WORK_MODE}
	workMode.Value, workMode.Source = best("work_mode")
	if overrides.WorkMode != "" {
		workMode.Value, workMode.Source = overrides.WorkMode, "override"
	}
	// Only the user gives a maturity.
	maturity := &jobv1.Category{Dimension: rulesv1.CategoryDimension_CATEGORY_DIMENSION_MATURITY, Value: "unknown"}
	if company.Maturity != "" {
		maturity.Value, maturity.Source = company.Maturity, "override"
	}
	// Only a board states the employment type.
	employment := &jobv1.Category{Dimension: rulesv1.CategoryDimension_CATEGORY_DIMENSION_EMPLOYMENT_TYPE, Value: "unknown"}
	if job.EmploymentType != "" && job.EmploymentType != "unknown" {
		employment.Value, employment.Source = job.EmploymentType, "ats"
	}
	return []*jobv1.Category{workMode, maturity, employment}, nil
}

func (s *service) flags(ctx context.Context, id int64) ([]*jobv1.JobRedFlag, error) {
	flags, err := s.db.JobRedFlags(ctx, id)
	if err != nil {
		return nil, err
	}
	overrides, err := s.db.GetJobOverrides(ctx, id)
	if err != nil {
		return nil, err
	}
	rank := map[string]int{"high": 0, "warn": 1, "info": 2}
	slices.SortStableFunc(flags, func(a, b store.RedFlag) int { return cmp.Compare(rank[a.Severity], rank[b.Severity]) })
	var out []*jobv1.JobRedFlag
	for _, f := range flags {
		out = append(out, &jobv1.JobRedFlag{
			Flag:      flagProto(f),
			Source:    f.Source,
			Dismissed: slices.Contains(overrides.DismissedRedFlags, f.ID),
		})
	}
	return out, nil
}

func (s *service) history(ctx context.Context, id int64, kind store.ATSKind) ([]*jobv1.SnapshotEntry, error) {
	// One more Snapshot gives the oldest entry something to differ from.
	snaps, err := s.db.JobSnapshots(ctx, id, maxSnapshots+1)
	if err != nil {
		return nil, err
	}
	var out []*jobv1.SnapshotEntry
	for i, snap := range snaps {
		entry := &jobv1.SnapshotEntry{FetchedTime: timestamppb.New(snap.FetchedAt)}
		if i > 0 {
			entry.ChangedFields = normalize.Changes(kind, snaps[i-1].Payload, snap.Payload)
		}
		out = append(out, entry)
	}
	if len(out) > maxSnapshots {
		out = out[1:]
	}
	return out, nil
}
