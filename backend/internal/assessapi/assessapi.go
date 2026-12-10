// Package assessapi serves AssessService.
package assessapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	assessv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/assess/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/assess/v1/assessv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/assess"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const (
	maxGoalsRunes = 8000
	maxFailed     = 100
)

// RuleSetJobs returns the ids of the Jobs that a Rule Set keeps, the best first.
// Zero is the default Rule Set. Its errors are Connect errors.
type RuleSetJobs func(ctx context.Context, ruleSetID int64) ([]int64, error)

// Handler returns the route prefix and HTTP handler for AssessService. A nil
// assessor means that there is no LLM, and every call is refused.
func Handler(db *store.Store, assessor *assess.Service, ruleSetJobs RuleSetJobs) (string, http.Handler) {
	s := &service{db: db, assessor: assessor, ruleSetJobs: ruleSetJobs}
	return assessv1connect.NewAssessServiceHandler(s, api.ReadLimit(),
		connect.WithInterceptors(connect.UnaryInterceptorFunc(s.needsLLM)))
}

type service struct {
	db          *store.Store
	assessor    *assess.Service
	ruleSetJobs RuleSetJobs
}

// needsLLM guards every call, also one that is added later.
func (s *service) needsLLM(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if s.assessor == nil {
			return nil, precondition("assessment is off")
		}
		return next(ctx, req)
	}
}

func precondition(message string) error {
	return connect.NewError(connect.CodeFailedPrecondition, errors.New(message))
}

// count fits a number of things, which is never negative, into a message.
func count(n int) int32 {
	if n < 0 || n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n)
}

func (s *service) GetOverview(
	ctx context.Context,
	_ *connect.Request[assessv1.GetOverviewRequest],
) (*connect.Response[assessv1.GetOverviewResponse], error) {
	res, err := s.overview(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "get assessment overview", err)
	}
	return connect.NewResponse(res), nil
}

func (s *service) overview(ctx context.Context) (*assessv1.GetOverviewResponse, error) {
	goals, err := s.db.Goals(ctx)
	if err != nil {
		return nil, err
	}
	waiting, err := s.db.AssessWaiting(ctx)
	if err != nil {
		return nil, err
	}
	usage, err := s.db.AssessmentUsage(ctx)
	if err != nil {
		return nil, err
	}
	failed, err := s.db.FailedAssessments(ctx, maxFailed)
	if err != nil {
		return nil, err
	}
	res := &assessv1.GetOverviewResponse{
		Goals:        goals,
		RunCap:       count(s.assessor.RunCap),
		Waiting:      count(waiting),
		InputTokens:  usage.InputTokens,
		OutputTokens: usage.OutputTokens,
	}
	for _, f := range failed {
		res.Failed = append(res.Failed, &assessv1.FailedAssessment{
			JobId: f.JobID, Title: f.Title, CompanyName: f.CompanyName, Error: api.ErrorText(f.Error),
		})
	}
	return res, nil
}

func (s *service) SetGoals(
	ctx context.Context,
	req *connect.Request[assessv1.SetGoalsRequest],
) (*connect.Response[assessv1.SetGoalsResponse], error) {
	goals := strings.TrimSpace(req.Msg.GetGoals())
	if utf8.RuneCountInString(goals) > maxGoalsRunes {
		return nil, api.Invalid("goals must have at most 8000 characters")
	}
	if err := s.db.SetGoals(ctx, goals); err != nil {
		return nil, api.Internal(ctx, "set goals", err)
	}
	return connect.NewResponse(&assessv1.SetGoalsResponse{}), nil
}

func (s *service) checkJob(ctx context.Context, id int64) error {
	if err := api.CheckID("job_id", id); err != nil {
		return err
	}
	_, err := s.db.GetJob(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return api.NotFound("no Job has this id")
	}
	if err != nil {
		return api.Internal(ctx, "find job", err)
	}
	return nil
}

func (s *service) checkGoals(ctx context.Context) error {
	goals, err := s.db.Goals(ctx)
	if err != nil {
		return api.Internal(ctx, "read goals", err)
	}
	if goals == "" {
		return precondition("write your Goals first")
	}
	return nil
}

func (s *service) GetAssessment(
	ctx context.Context,
	req *connect.Request[assessv1.GetAssessmentRequest],
) (*connect.Response[assessv1.GetAssessmentResponse], error) {
	if err := s.checkJob(ctx, req.Msg.GetJobId()); err != nil {
		return nil, err
	}
	got, err := s.assessor.Get(ctx, req.Msg.GetJobId())
	if err != nil {
		return nil, api.Internal(ctx, "get assessment", err)
	}
	return connect.NewResponse(&assessv1.GetAssessmentResponse{
		Assessment: assessmentProto(got), Queued: got.Queued,
	}), nil
}

func assessmentProto(r assess.Result) *assessv1.Assessment {
	a := r.Assessment
	if a == nil {
		return nil
	}
	return &assessv1.Assessment{
		Failed:             a.Failed,
		Error:              api.ErrorText(a.Error),
		Fit:                a.Fit,
		FitRationale:       a.Rationale,
		WorkMode:           a.WorkMode,
		WorkModeConfidence: a.Confidence,
		Model:              a.Model,
		Stale:              r.Stale,
		InputTokens:        a.InputTokens,
		OutputTokens:       a.OutputTokens,
		AssessedTime:       timestamppb.New(a.AssessedAt),
	}
}

func (s *service) AssessJob(
	ctx context.Context,
	req *connect.Request[assessv1.AssessJobRequest],
) (*connect.Response[assessv1.AssessJobResponse], error) {
	if err := s.checkJob(ctx, req.Msg.GetJobId()); err != nil {
		return nil, err
	}
	if err := s.checkGoals(ctx); err != nil {
		return nil, err
	}
	if err := s.assessor.Queue(ctx, req.Msg.GetJobId()); err != nil {
		return nil, api.Internal(ctx, "queue assessment", err)
	}
	return connect.NewResponse(&assessv1.AssessJobResponse{}), nil
}

func (s *service) AssessRuleSet(
	ctx context.Context,
	req *connect.Request[assessv1.AssessRuleSetRequest],
) (*connect.Response[assessv1.AssessRuleSetResponse], error) {
	id := req.Msg.GetRuleSetId()
	if id < 0 {
		return nil, api.Invalid("rule_set_id must not be negative")
	}
	if err := s.checkGoals(ctx); err != nil {
		return nil, err
	}
	ids, err := s.ruleSetJobs(ctx, id)
	if err != nil {
		return nil, err
	}
	queued, err := s.assessor.QueueMany(ctx, ids)
	if err != nil {
		return nil, api.Internal(ctx, "queue assessments", err)
	}
	return connect.NewResponse(&assessv1.AssessRuleSetResponse{Queued: count(queued)}), nil
}
