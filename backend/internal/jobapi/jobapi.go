// Package jobapi serves JobService.
package jobapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1/jobv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/cluster"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Option changes how the service runs.
type Option func(*service)

// WithClock sets the time that ages and the result cache count from.
func WithClock(now func() time.Time) Option {
	return func(s *service) { s.now = now }
}

// WithEmbeddings turns on similarity, with the vectors of model.
func WithEmbeddings(model string) Option {
	return func(s *service) { s.model = model }
}

// WithClusters serves the clusters of similar Jobs. It is for use with
// WithEmbeddings.
func WithClusters(clusters *cluster.Service) Option {
	return func(s *service) { s.clusters = clusters }
}

// DefaultResult returns a function that gives the ids of the Jobs that the
// default Rule Set keeps, in the order that the list shows them.
func DefaultResult(db *store.Store, model string) func(context.Context) ([]int64, error) {
	result := RuleSetResult(db, model)
	return func(ctx context.Context) ([]int64, error) { return result(ctx, 0) }
}

// RuleSetResult is DefaultResult for the Rule Set with an id. Zero is the
// default one.
func RuleSetResult(db *store.Store, model string) func(context.Context, int64) ([]int64, error) {
	return func(ctx context.Context, ruleSetID int64) ([]int64, error) {
		// A service of its own, so that this result takes no place in the cache.
		s := &service{db: db, now: time.Now, model: model}
		request := &jobv1.ListJobsRequest{}
		if ruleSetID != 0 {
			request.RuleSet = &jobv1.ListJobsRequest_RuleSetId{RuleSetId: ruleSetID}
		}
		set, _, err := s.ruleSet(ctx, request)
		if err != nil {
			return nil, err
		}
		jobs, err := s.ranked(ctx, set, request)
		if err != nil {
			return nil, err
		}
		ids := make([]int64, len(jobs))
		for i, j := range jobs {
			ids[i] = j.id
		}
		return ids, nil
	}
}

// Handler returns the route prefix and HTTP handler for JobService.
func Handler(db *store.Store, options ...Option) (string, http.Handler) {
	s := &service{db: db, now: time.Now}
	for _, option := range options {
		option(s)
	}
	return jobv1connect.NewJobServiceHandler(s, api.Options())
}

type service struct {
	db    *store.Store
	now   func() time.Time
	cache cache
	// model is empty when embeddings are off.
	model string
	// clusters is nil when embeddings are off.
	clusters *cluster.Service
}

// checkJob rejects an id that is not the id of a Job.
func (s *service) checkJob(ctx context.Context, id int64) error {
	if err := api.CheckID("id", id); err != nil {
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

func toProto(j store.ListedJob) *jobv1.Job {
	var flags []*jobv1.RedFlag
	for _, f := range j.RedFlags {
		flags = append(flags, flagProto(f))
	}
	return &jobv1.Job{
		WorkMode:        j.WorkMode,
		RedFlags:        flags,
		Id:              j.ID,
		CompanyId:       j.CompanyID,
		CompanyName:     j.CompanyName,
		Title:           j.Title,
		Url:             j.URL,
		Department:      j.Department,
		Locations:       j.Locations,
		SalaryMin:       j.SalaryMin,
		SalaryMax:       j.SalaryMax,
		SalaryCurrency:  j.SalaryCurrency,
		EmploymentType:  j.EmploymentType,
		FirstSeenTime:   timestamppb.New(j.FirstSeen),
		AgeBasisTime:    timestamppb.New(j.AgeBasis),
		Closed:          j.Closed,
		Ignored:         j.Ignored,
		CompanyDisabled: j.CompanyDisabled,
		Starred:         j.Starred,
		Applied:         j.Applied,
		Fit:             j.Fit,
	}
}

func flagProto(f store.RedFlag) *jobv1.RedFlag {
	return &jobv1.RedFlag{Id: f.ID, Severity: f.Severity, Reason: f.Reason, Evidence: f.Evidence}
}

func respond[T any](message *T) (*connect.Response[T], error) {
	return connect.NewResponse(message), nil
}
