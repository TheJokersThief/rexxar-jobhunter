// Package jobapi serves JobService.
package jobapi

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1/jobv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

// Handler returns the route prefix and HTTP handler for JobService.
func Handler(db *store.Store) (string, http.Handler) {
	return jobv1connect.NewJobServiceHandler(&service{db: db})
}

type service struct {
	db *store.Store
}

func (s *service) ListJobs(
	ctx context.Context,
	req *connect.Request[jobv1.ListJobsRequest],
) (*connect.Response[jobv1.ListJobsResponse], error) {
	size := int(req.Msg.GetPageSize())
	switch {
	case size < 0:
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("page_size must not be negative"))
	case size == 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}
	offset, err := parsePageToken(req.Msg.GetPageToken())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("page_token is not valid"))
	}

	// One more Job than the page shows whether a next page exists.
	jobs, err := s.db.ListOpenJobs(ctx, size+1, offset)
	if err != nil {
		slog.ErrorContext(ctx, "list jobs", "error", err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("internal error"))
	}
	res := &jobv1.ListJobsResponse{}
	if len(jobs) > size {
		jobs = jobs[:size]
		res.NextPageToken = pageToken(offset + int64(size))
	}
	for _, j := range jobs {
		res.Jobs = append(res.Jobs, toProto(j))
	}
	return connect.NewResponse(res), nil
}

func (s *service) RerunNormalizer(
	ctx context.Context,
	req *connect.Request[jobv1.RerunNormalizerRequest],
) (*connect.Response[jobv1.RerunNormalizerResponse], error) {
	queued, err := normalize.QueueStale(ctx, s.db, req.Msg.GetCompanyId(), time.Now())
	if err != nil {
		slog.ErrorContext(ctx, "rerun normalizer", "error", err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("internal error"))
	}
	// A database holds far fewer Jobs than an int32 counts.
	return connect.NewResponse(&jobv1.RerunNormalizerResponse{Queued: int32(queued)}), nil //nolint:gosec
}

func pageToken(offset int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(offset, 10)))
}

// parsePageToken returns the offset of a token. An empty token is the first page.
func parsePageToken(token string) (int64, error) {
	if token == "" {
		return 0, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0, err
	}
	offset, err := strconv.ParseInt(string(b), 10, 64)
	if err == nil && offset < 0 {
		err = errors.New("negative offset")
	}
	return offset, err
}

func toProto(j store.OpenJob) *jobv1.Job {
	var flags []*jobv1.RedFlag
	for _, f := range j.RedFlags {
		flags = append(flags, &jobv1.RedFlag{Id: f.ID, Severity: f.Severity, Reason: f.Reason, Evidence: f.Evidence})
	}
	return &jobv1.Job{
		WorkMode:       j.WorkMode,
		RedFlags:       flags,
		Id:             j.ID,
		CompanyId:      j.CompanyID,
		CompanyName:    j.CompanyName,
		Title:          j.Title,
		Url:            j.URL,
		Department:     j.Department,
		Locations:      j.Locations,
		SalaryMin:      j.SalaryMin,
		SalaryMax:      j.SalaryMax,
		SalaryCurrency: j.SalaryCurrency,
		EmploymentType: j.EmploymentType,
		FirstSeenTime:  timestamppb.New(j.FirstSeen),
		AgeBasisTime:   timestamppb.New(j.AgeBasis),
	}
}
