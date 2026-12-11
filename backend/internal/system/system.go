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

// Option changes what the service reports.
type Option func(*service)

// WithEmbeddings reports that embeddings are on.
func WithEmbeddings() Option {
	return func(s *service) { s.embeddings = true }
}

// WithAssessment reports that an LLM assesses Jobs.
func WithAssessment() Option {
	return func(s *service) { s.assessment = true }
}

// WithTelemetry reports that the server keeps telemetry for its view.
func WithTelemetry() Option {
	return func(s *service) { s.telemetry = true }
}

// Handler returns the route prefix and HTTP handler for SystemService.
func Handler(version string, db *store.Store, options ...Option) (string, http.Handler) {
	s := &service{version: version, db: db}
	for _, option := range options {
		option(s)
	}
	return systemv1connect.NewSystemServiceHandler(s, api.Options())
}

type service struct {
	version    string
	db         *store.Store
	embeddings bool
	assessment bool
	telemetry  bool
}

func (s *service) GetStatus(
	ctx context.Context,
	_ *connect.Request[systemv1.GetStatusRequest],
) (*connect.Response[systemv1.GetStatusResponse], error) {
	res := &systemv1.GetStatusResponse{Version: s.version, EmbeddingsEnabled: s.embeddings, AssessmentEnabled: s.assessment, TelemetryEnabled: s.telemetry}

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
