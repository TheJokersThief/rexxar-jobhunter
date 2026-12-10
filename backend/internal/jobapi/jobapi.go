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
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Option changes how the service runs.
type Option func(*service)

// WithClock sets the time that ages and the result cache count from.
func WithClock(now func() time.Time) Option {
	return func(s *service) { s.now = now }
}

// WithEmbeddings turns on stars and similarity, with the vectors of model.
func WithEmbeddings(model string) Option {
	return func(s *service) { s.model = model }
}

// Handler returns the route prefix and HTTP handler for JobService.
func Handler(db *store.Store, options ...Option) (string, http.Handler) {
	s := &service{db: db, now: time.Now}
	for _, option := range options {
		option(s)
	}
	return jobv1connect.NewJobServiceHandler(s, api.ReadLimit())
}

type service struct {
	db    *store.Store
	now   func() time.Time
	cache cache
	// model is empty when embeddings are off.
	model string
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
	}
}

func flagProto(f store.RedFlag) *jobv1.RedFlag {
	return &jobv1.RedFlag{Id: f.ID, Severity: f.Severity, Reason: f.Reason, Evidence: f.Evidence}
}

func respond[T any](message *T) (*connect.Response[T], error) {
	return connect.NewResponse(message), nil
}
