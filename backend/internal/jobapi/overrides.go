package jobapi

import (
	"context"
	"slices"
	"strings"

	"connectrpc.com/connect"

	jobv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/job/v1"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

func (s *service) SetJobIgnored(
	ctx context.Context,
	req *connect.Request[jobv1.SetJobIgnoredRequest],
) (*connect.Response[jobv1.SetJobIgnoredResponse], error) {
	if err := s.checkJob(ctx, req.Msg.GetId()); err != nil {
		return nil, err
	}
	if err := s.db.SetJobIgnored(ctx, req.Msg.GetId(), req.Msg.GetIgnored()); err != nil {
		return nil, api.Internal(ctx, "set job ignored", err)
	}
	return respond(&jobv1.SetJobIgnoredResponse{})
}

func (s *service) SetJobWorkMode(
	ctx context.Context,
	req *connect.Request[jobv1.SetJobWorkModeRequest],
) (*connect.Response[jobv1.SetJobWorkModeResponse], error) {
	mode := req.Msg.GetWorkMode()
	if mode != "" && !rules.ValidCategoryValue(rulesv1.CategoryDimension_CATEGORY_DIMENSION_WORK_MODE, mode) {
		return nil, api.Invalid("work_mode must be onsite, hybrid, remote or empty")
	}
	if err := s.checkJob(ctx, req.Msg.GetId()); err != nil {
		return nil, err
	}
	if err := s.db.SetJobWorkModeOverride(ctx, req.Msg.GetId(), mode); err != nil {
		return nil, api.Internal(ctx, "set job work mode", err)
	}
	return respond(&jobv1.SetJobWorkModeResponse{})
}

func (s *service) DismissRedFlag(
	ctx context.Context,
	req *connect.Request[jobv1.DismissRedFlagRequest],
) (*connect.Response[jobv1.DismissRedFlagResponse], error) {
	id, flag := req.Msg.GetJobId(), req.Msg.GetFlagId()
	if err := s.checkFlag(ctx, id, flag); err != nil {
		return nil, err
	}
	flags, err := s.db.JobRedFlags(ctx, id)
	if err != nil {
		return nil, api.Internal(ctx, "dismiss red flag", err)
	}
	if !slices.ContainsFunc(flags, func(f store.RedFlag) bool { return f.ID == flag }) {
		return nil, api.NotFound("the Job has no such Red Flag")
	}
	if err := s.db.DismissRedFlag(ctx, id, flag); err != nil {
		return nil, api.Internal(ctx, "dismiss red flag", err)
	}
	return respond(&jobv1.DismissRedFlagResponse{})
}

// UndismissRedFlag does not ask that the Job still has the flag, so that an old
// dismissal can always be removed.
func (s *service) UndismissRedFlag(
	ctx context.Context,
	req *connect.Request[jobv1.UndismissRedFlagRequest],
) (*connect.Response[jobv1.UndismissRedFlagResponse], error) {
	if err := s.checkFlag(ctx, req.Msg.GetJobId(), req.Msg.GetFlagId()); err != nil {
		return nil, err
	}
	if err := s.db.UndismissRedFlag(ctx, req.Msg.GetJobId(), req.Msg.GetFlagId()); err != nil {
		return nil, api.Internal(ctx, "undismiss red flag", err)
	}
	return respond(&jobv1.UndismissRedFlagResponse{})
}

func (s *service) checkFlag(ctx context.Context, jobID int64, flagID string) error {
	if strings.TrimSpace(flagID) == "" || len(flagID) > 200 {
		return api.Invalid("flag_id must have 1 to 200 bytes")
	}
	return s.checkJob(ctx, jobID)
}
