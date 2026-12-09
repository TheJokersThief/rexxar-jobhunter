// Package system serves SystemService, the backend's report on its own health.
package system

import (
	"context"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"

	systemv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/system/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/system/v1/systemv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Handler returns the route prefix and HTTP handler for SystemService.
func Handler(version string, db *store.Store) (string, http.Handler) {
	return systemv1connect.NewSystemServiceHandler(&service{version: version, db: db})
}

type service struct {
	version string
	db      *store.Store
}

func (s *service) GetStatus(
	ctx context.Context,
	_ *connect.Request[systemv1.GetStatusRequest],
) (*connect.Response[systemv1.GetStatusResponse], error) {
	res := &systemv1.GetStatusResponse{Version: s.version}

	schema, err := s.db.Check(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "database check failed", "error", err)
	} else {
		res.DatabaseReachable = true
		res.SchemaVersion = schema
		s.addQueueStats(ctx, res)
	}
	return connect.NewResponse(res), nil
}

// A failed read leaves the counts out, so that the status still answers.
func (s *service) addQueueStats(ctx context.Context, res *systemv1.GetStatusResponse) {
	stats, err := s.db.QueueStats(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "queue stats", "error", err)
		return
	}
	res.QueueDepth = stats.Depth
	res.DeadItemCount = stats.Dead
	res.LastPollTime = api.Timestamp(stats.LastPoll)
}
