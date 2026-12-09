// Package companyapi serves CompanyService.
package companyapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"

	companyv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1/companyv1connect"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Handler returns the route prefix and HTTP handler for CompanyService. client
// reads a board before its Company is added.
func Handler(db *store.Store, client *ats.Client) (string, http.Handler) {
	return companyv1connect.NewCompanyServiceHandler(&service{db: db, ats: client})
}

type service struct {
	db  *store.Store
	ats *ats.Client
}

func (s *service) AddCompany(
	ctx context.Context,
	req *connect.Request[companyv1.AddCompanyRequest],
) (*connect.Response[companyv1.AddCompanyResponse], error) {
	board, err := parseBoardURL(req.Msg.GetUrl())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	postings, err := s.ats.Jobs(ctx, string(board.kind), board.slug)
	if errors.Is(err, ats.ErrNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no job board exists at this address"))
	}
	if err != nil {
		slog.WarnContext(ctx, "test read of board failed", "kind", board.kind, "slug", board.slug, "error", err)
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("could not read the job board, try again later"))
	}

	name := strings.TrimSpace(req.Msg.GetName())
	if name == "" {
		name = board.name
	}
	company, err := s.db.CreateCompany(ctx, store.NewCompany{Name: name, ATSKind: board.kind, Slug: board.slug})
	if errors.Is(err, store.ErrDuplicate) {
		return nil, connect.NewError(connect.CodeAlreadyExists, errors.New("this job board was added before"))
	}
	if err != nil {
		return nil, internal(ctx, "add company", err)
	}

	// The Company is saved, so a failure here must not fail the call. The
	// scheduler queues the poll later.
	now := time.Now()
	if _, err := queue.EnqueuePoll(context.WithoutCancel(ctx), s.db, company.ID, now, now); err != nil {
		slog.ErrorContext(ctx, "queue first poll", "company_id", company.ID, "error", err)
	}

	return connect.NewResponse(&companyv1.AddCompanyResponse{
		Company:       toProto(company),
		PostingsFound: int32(len(postings)), //nolint:gosec // The response size cap keeps the count far below the limit.
	}), nil
}

func (s *service) ListCompanies(
	ctx context.Context,
	_ *connect.Request[companyv1.ListCompaniesRequest],
) (*connect.Response[companyv1.ListCompaniesResponse], error) {
	companies, err := s.db.ListCompanies(ctx)
	if err != nil {
		return nil, internal(ctx, "list companies", err)
	}
	res := &companyv1.ListCompaniesResponse{}
	for _, c := range companies {
		res.Companies = append(res.Companies, toProto(c))
	}
	return connect.NewResponse(res), nil
}

func (s *service) SetCompanyEnabled(
	ctx context.Context,
	req *connect.Request[companyv1.SetCompanyEnabledRequest],
) (*connect.Response[companyv1.SetCompanyEnabledResponse], error) {
	id := req.Msg.GetId()
	err := s.db.SetCompanyEnabled(ctx, id, req.Msg.GetEnabled())
	if errors.Is(err, store.ErrNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no company has this id"))
	}
	if err != nil {
		return nil, internal(ctx, "set company enabled", err)
	}
	company, err := s.db.GetCompany(ctx, id)
	if err != nil {
		return nil, internal(ctx, "set company enabled", err)
	}
	return connect.NewResponse(&companyv1.SetCompanyEnabledResponse{Company: toProto(company)}), nil
}

// internal logs the cause and keeps it from the caller.
func internal(ctx context.Context, doing string, err error) error {
	slog.ErrorContext(ctx, doing, "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

var atsKinds = map[store.ATSKind]companyv1.AtsKind{
	store.Greenhouse: companyv1.AtsKind_ATS_KIND_GREENHOUSE,
	store.Lever:      companyv1.AtsKind_ATS_KIND_LEVER,
	store.Ashby:      companyv1.AtsKind_ATS_KIND_ASHBY,
}

func toProto(c store.Company) *companyv1.Company {
	return &companyv1.Company{
		Id:      c.ID,
		Name:    c.Name,
		AtsKind: atsKinds[c.ATSKind],
		Slug:    c.Slug,
		Enabled: c.Enabled,
	}
}
