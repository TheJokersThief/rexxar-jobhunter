// Package rulesetapi serves RuleSetService.
package rulesetapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	rulesetv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/ruleset/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/ruleset/v1/rulesetv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Handler returns the route prefix and HTTP handler for RuleSetService.
func Handler(db *store.Store) (string, http.Handler) {
	return rulesetv1connect.NewRuleSetServiceHandler(&service{db: db}, api.ReadLimit())
}

type service struct {
	db *store.Store
}

func (s *service) ListRuleSets(
	ctx context.Context,
	_ *connect.Request[rulesetv1.ListRuleSetsRequest],
) (*connect.Response[rulesetv1.ListRuleSetsResponse], error) {
	sets, err := s.db.ListRuleSets(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "list rule sets", err)
	}
	res := &rulesetv1.ListRuleSetsResponse{}
	for _, set := range sets {
		res.RuleSets = append(res.RuleSets, toProto(set))
	}
	return connect.NewResponse(res), nil
}

func (s *service) GetRuleSet(
	ctx context.Context,
	req *connect.Request[rulesetv1.GetRuleSetRequest],
) (*connect.Response[rulesetv1.GetRuleSetResponse], error) {
	set, err := s.read(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&rulesetv1.GetRuleSetResponse{RuleSet: toProto(set)}), nil
}

func (s *service) CreateRuleSet(
	ctx context.Context,
	req *connect.Request[rulesetv1.CreateRuleSetRequest],
) (*connect.Response[rulesetv1.CreateRuleSetResponse], error) {
	if err := check(req.Msg.GetRuleSet()); err != nil {
		return nil, err
	}
	set, err := s.db.CreateRuleSet(ctx, req.Msg.GetRuleSet())
	if err != nil {
		return nil, storeError(ctx, "create rule set", err)
	}
	return connect.NewResponse(&rulesetv1.CreateRuleSetResponse{RuleSet: toProto(set)}), nil
}

func (s *service) UpdateRuleSet(
	ctx context.Context,
	req *connect.Request[rulesetv1.UpdateRuleSetRequest],
) (*connect.Response[rulesetv1.UpdateRuleSetResponse], error) {
	id := req.Msg.GetId()
	if err := api.CheckID("id", id); err != nil {
		return nil, err
	}
	if err := check(req.Msg.GetRuleSet()); err != nil {
		return nil, err
	}
	if err := s.db.UpdateRuleSet(ctx, id, req.Msg.GetRuleSet()); err != nil {
		return nil, storeError(ctx, "update rule set", err)
	}
	set, err := s.read(ctx, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&rulesetv1.UpdateRuleSetResponse{RuleSet: toProto(set)}), nil
}

func (s *service) DeleteRuleSet(
	ctx context.Context,
	req *connect.Request[rulesetv1.DeleteRuleSetRequest],
) (*connect.Response[rulesetv1.DeleteRuleSetResponse], error) {
	if err := api.CheckID("id", req.Msg.GetId()); err != nil {
		return nil, err
	}
	if err := s.db.DeleteRuleSet(ctx, req.Msg.GetId()); err != nil {
		return nil, storeError(ctx, "delete rule set", err)
	}
	return connect.NewResponse(&rulesetv1.DeleteRuleSetResponse{}), nil
}

func (s *service) SetDefaultRuleSet(
	ctx context.Context,
	req *connect.Request[rulesetv1.SetDefaultRuleSetRequest],
) (*connect.Response[rulesetv1.SetDefaultRuleSetResponse], error) {
	// A default that does not load would stop the Job list.
	if _, err := s.read(ctx, req.Msg.GetId()); err != nil {
		return nil, err
	}
	if err := s.db.SetDefaultRuleSet(ctx, req.Msg.GetId()); err != nil {
		return nil, storeError(ctx, "set default rule set", err)
	}
	return connect.NewResponse(&rulesetv1.SetDefaultRuleSetResponse{}), nil
}

func (s *service) MarkRuleSetSeen(
	ctx context.Context,
	req *connect.Request[rulesetv1.MarkRuleSetSeenRequest],
) (*connect.Response[rulesetv1.MarkRuleSetSeenResponse], error) {
	id := req.Msg.GetId()
	if err := api.CheckID("id", id); err != nil {
		return nil, err
	}
	at := time.Now()
	if asked := req.Msg.GetTime(); asked != nil {
		if err := asked.CheckValid(); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("time: %w", err))
		}
		if asked.AsTime().Before(at) {
			at = asked.AsTime()
		}
	}
	// The list gives the load errors too, so a broken Rule Set can still be marked.
	var previous time.Time
	all, err := s.db.ListRuleSets(ctx)
	if err != nil {
		return nil, storeError(ctx, "mark rule set seen", err)
	}
	for _, set := range all {
		if set.ID == id {
			previous = set.LastViewed
		}
	}
	if err := s.db.MarkRuleSetSeen(ctx, id, at); err != nil {
		return nil, storeError(ctx, "mark rule set seen", err)
	}
	set, err := s.read(ctx, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&rulesetv1.MarkRuleSetSeenResponse{
		RuleSet:            toProto(set),
		PreviousViewedTime: timestamppb.New(previous),
	}), nil
}

// read returns a Rule Set that loads.
func (s *service) read(ctx context.Context, id int64) (store.StoredRuleSet, error) {
	if err := api.CheckID("id", id); err != nil {
		return store.StoredRuleSet{}, err
	}
	set, err := s.db.GetRuleSet(ctx, id)
	if err == nil && loadError(set) != nil {
		err = store.ErrInvalidRuleSet
	}
	if err != nil {
		return store.StoredRuleSet{}, storeError(ctx, "get rule set", err)
	}
	return set, nil
}

func check(set *rulesv1.RuleSet) error {
	if err := rules.Validate(set); err != nil {
		return api.Invalid(err.Error())
	}
	return nil
}

func storeError(ctx context.Context, doing string, err error) error {
	var code connect.Code
	var message string
	switch {
	case errors.Is(err, store.ErrNotFound):
		code, message = connect.CodeNotFound, "no Rule Set has this id"
	case errors.Is(err, store.ErrDuplicate):
		code, message = connect.CodeAlreadyExists, "another Rule Set has this name"
	case errors.Is(err, store.ErrDefaultRuleSet):
		code, message = connect.CodeFailedPrecondition, "make another Rule Set the default first"
	case errors.Is(err, store.ErrInvalidRuleSet):
		code, message = connect.CodeFailedPrecondition, "the Rule Set does not load, replace or delete it"
	default:
		return api.Internal(ctx, doing, err)
	}
	return connect.NewError(code, errors.New(message))
}

// loadError says why a stored Rule Set cannot be used: it does not decode, or
// this build does not accept it.
func loadError(s store.StoredRuleSet) error {
	if s.Err != nil {
		return s.Err
	}
	return rules.Validate(s.RuleSet)
}

func toProto(s store.StoredRuleSet) *rulesetv1.SavedRuleSet {
	out := &rulesetv1.SavedRuleSet{Id: s.ID, Name: s.Name, IsDefault: s.IsDefault, RuleSet: s.RuleSet}
	if err := loadError(s); err != nil {
		out.RuleSet, out.LoadError = nil, err.Error()
	}
	if !s.LastViewed.IsZero() {
		out.LastViewedTime = timestamppb.New(s.LastViewed)
	}
	return out
}
