// Package pipelineapi serves PipelineService.
package pipelineapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	pipelinev1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/pipeline/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/pipeline/v1/pipelinev1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Handler returns the route prefix and HTTP handler for PipelineService.
func Handler(db *store.Store) (string, http.Handler) {
	return pipelinev1connect.NewPipelineServiceHandler(&service{db: db}, api.ReadLimit())
}

type service struct {
	db *store.Store
}

func (s *service) GetPipelineStatus(
	ctx context.Context,
	_ *connect.Request[pipelinev1.GetPipelineStatusRequest],
) (*connect.Response[pipelinev1.GetPipelineStatusResponse], error) {
	stats, err := s.db.QueueStats(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "pipeline status", err)
	}
	return connect.NewResponse(&pipelinev1.GetPipelineStatusResponse{
		QueueDepth:    stats.Depth,
		DeadItemCount: stats.Dead,
		LastPollTime:  api.Timestamp(stats.LastPoll),
	}), nil
}

func (s *service) ListDeadWorkItems(
	ctx context.Context,
	req *connect.Request[pipelinev1.ListDeadWorkItemsRequest],
) (*connect.Response[pipelinev1.ListDeadWorkItemsResponse], error) {
	size, err := api.PageSize(req.Msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	// The token is the last id of the page before, so a retry does not shift
	// the pages.
	after, err := api.ParsePageToken(req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	// One more item than the page shows whether a next page exists.
	items, err := s.db.DeadWorkItemsAfter(ctx, after, size+1)
	if err != nil {
		return nil, api.Internal(ctx, "list dead work items", err)
	}
	res := &pipelinev1.ListDeadWorkItemsResponse{}
	if len(items) > size {
		items = items[:size]
		res.NextPageToken = api.PageToken(items[size-1].ID)
	}
	for _, w := range items {
		res.WorkItems = append(res.WorkItems, &pipelinev1.WorkItem{
			Id:          w.ID,
			Kind:        w.Kind,
			Payload:     w.Payload,
			Attempts:    int32(w.Attempts), //nolint:gosec // An item stops after a few attempts.
			LastError:   api.ErrorText(w.LastError),
			CreatedTime: timestamppb.New(w.CreatedAt),
		})
	}
	return connect.NewResponse(res), nil
}

func (s *service) RetryWorkItem(
	ctx context.Context,
	req *connect.Request[pipelinev1.RetryWorkItemRequest],
) (*connect.Response[pipelinev1.RetryWorkItemResponse], error) {
	if err := api.CheckID("id", req.Msg.GetId()); err != nil {
		return nil, err
	}
	err := s.db.RetryWorkItem(ctx, req.Msg.GetId(), time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return nil, api.NotFound("no dead Work Item has this id")
	}
	if err != nil {
		return nil, api.Internal(ctx, "retry work item", err)
	}
	return connect.NewResponse(&pipelinev1.RetryWorkItemResponse{}), nil
}

func (s *service) RerunNormalizer(
	ctx context.Context,
	req *connect.Request[pipelinev1.RerunNormalizerRequest],
) (*connect.Response[pipelinev1.RerunNormalizerResponse], error) {
	if req.Msg.GetCompanyId() < 0 {
		return nil, api.Invalid("company_id must not be negative")
	}
	queued, err := normalize.QueueStale(ctx, s.db, req.Msg.GetCompanyId(), time.Now())
	if err != nil {
		return nil, api.Internal(ctx, "rerun normalizer", err)
	}
	// A database holds far fewer Jobs than an int32 counts.
	return connect.NewResponse(&pipelinev1.RerunNormalizerResponse{Queued: int32(queued)}), nil //nolint:gosec
}
