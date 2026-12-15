package jobapi

import (
	"context"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
)

func (s *service) SetJobApplied(
	ctx context.Context,
	req *connect.Request[jobv1.SetJobAppliedRequest],
) (*connect.Response[jobv1.SetJobAppliedResponse], error) {
	if err := s.checkJob(ctx, req.Msg.GetId()); err != nil {
		return nil, err
	}
	if err := s.db.SetJobApplied(ctx, req.Msg.GetId(), req.Msg.GetApplied(), s.now()); err != nil {
		return nil, api.Internal(ctx, "set job applied", err)
	}
	return respond(&jobv1.SetJobAppliedResponse{})
}
