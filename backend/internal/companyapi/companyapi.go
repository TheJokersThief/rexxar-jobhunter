// Package companyapi serves CompanyService.
package companyapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	companyv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/company/v1/companyv1connect"
	rulesv1 "github.com/TheJokersThief/rexxar-jobhunter/backend/gen/proto/rexxar/rules/v1"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/api"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/queue"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

// Handler returns the route prefix and HTTP handler for CompanyService. client
// reads a board before its Company is added.
func Handler(db *store.Store, client *ats.Client) (string, http.Handler) {
	return companyv1connect.NewCompanyServiceHandler(&service{db: db, ats: client}, api.Options())
}

type service struct {
	db  *store.Store
	ats *ats.Client
}

// boardInput is what the two requests that name a board share.
type boardInput interface {
	GetUrl() string
	GetAtsKind() companyv1.AtsKind
	GetSlug() string
}

func parseBoard(in boardInput) (boardRef, error) {
	if in.GetAtsKind() == companyv1.AtsKind_ATS_KIND_UNSPECIFIED && in.GetSlug() == "" {
		return parseBoardURL(in.GetUrl())
	}
	if in.GetUrl() != "" {
		return boardRef{}, errBoardSlug
	}
	var kind store.ATSKind
	for k, v := range atsKinds {
		if v == in.GetAtsKind() {
			kind = k
		}
	}
	return parseBoardSlug(kind, in.GetSlug())
}

// readBoard parses the input and fetches the board. Its errors are for the caller.
func (s *service) readBoard(ctx context.Context, in boardInput) (boardRef, []ats.Posting, error) {
	board, err := parseBoard(in)
	if err != nil {
		return boardRef{}, nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	postings, err := s.ats.Jobs(ctx, string(board.kind), board.slug)
	// SmartRecruiters answers for a name that it does not know with an empty
	// list. A Poll accepts such a list, because a board can empty.
	if err == nil && board.kind == store.SmartRecruiters && len(postings) == 0 {
		return boardRef{}, nil, connect.NewError(connect.CodeNotFound,
			errors.New("no job board with open jobs exists at this address"))
	}
	if board.kind == store.Careers {
		if err == nil && len(postings) == 0 {
			return boardRef{}, nil, connect.NewError(connect.CodeNotFound, errors.New("no job pages in this sitemap"))
		}
		if err == nil {
			err = s.readJobPage(ctx, board, postings[0])
		}
		if errors.Is(err, ats.ErrBlocked) {
			return boardRef{}, nil, connect.NewError(connect.CodeFailedPrecondition,
				errors.New("the site does not allow automated access"))
		}
		if errors.Is(err, errJobData) {
			return boardRef{}, nil, connect.NewError(connect.CodeFailedPrecondition, errJobData)
		}
	}
	if errors.Is(err, ats.ErrNotFound) {
		return boardRef{}, nil, connect.NewError(connect.CodeNotFound, errors.New("no job board exists at this address"))
	}
	if err != nil {
		slog.WarnContext(ctx, "test read of board failed", "kind", board.kind, "slug", board.slug, "error", err)
		return boardRef{}, nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("could not read the job board, try again later"))
	}
	return board, postings, nil
}

var errJobData = errors.New("the job pages have no job data that can be read")

// readJobPage checks that the job data of a careers site can be read, because a
// sitemap does not show this.
func (s *service) readJobPage(ctx context.Context, board boardRef, p ats.Posting) error {
	_, err := s.ats.Detail(ctx, string(board.kind), board.slug, p.ExternalID)
	if err == nil || errors.Is(err, ats.ErrBlocked) {
		return err
	}
	slog.WarnContext(ctx, "test read of job page failed", "slug", board.slug, "error", err)
	return errJobData
}

func (s *service) PreviewCompany(
	ctx context.Context,
	req *connect.Request[companyv1.PreviewCompanyRequest],
) (*connect.Response[companyv1.PreviewCompanyResponse], error) {
	board, postings, err := s.readBoard(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	companies, err := s.db.ListCompanies(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "preview company", err)
	}
	return connect.NewResponse(&companyv1.PreviewCompanyResponse{
		AtsKind:       atsKinds[board.kind],
		Slug:          board.slug,
		PostingsFound: int32(len(postings)), //nolint:gosec // The response size cap keeps the count far below the limit.
		Titles:        titles(postings),
		AlreadyExists: slices.ContainsFunc(companies, func(c store.Company) bool {
			return c.ATSKind == board.kind && c.Slug == board.slug
		}),
	}), nil
}

// titles gives the first few titles, each cut because a board is not trusted.
func titles(postings []ats.Posting) []string {
	var out []string
	for _, p := range postings {
		title := []rune(strings.TrimSpace(p.Title))
		if len(title) > 0 && len(out) < 5 {
			out = append(out, string(title[:min(len(title), 200)]))
		}
	}
	return out
}

func (s *service) AddCompany(
	ctx context.Context,
	req *connect.Request[companyv1.AddCompanyRequest],
) (*connect.Response[companyv1.AddCompanyResponse], error) {
	board, postings, err := s.readBoard(ctx, req.Msg)
	if err != nil {
		return nil, err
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
		return nil, api.Internal(ctx, "add company", err)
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
		return nil, api.Internal(ctx, "list companies", err)
	}
	statuses, err := s.db.PollStatuses(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "list companies", err)
	}
	res := &companyv1.ListCompaniesResponse{}
	for _, c := range companies {
		out := toProto(c)
		if status, ok := statuses[c.ID]; ok {
			out.PollStatus = pollStatus(status)
		}
		res.Companies = append(res.Companies, out)
	}
	return connect.NewResponse(res), nil
}

func (s *service) SetCompanyEnabled(
	ctx context.Context,
	req *connect.Request[companyv1.SetCompanyEnabledRequest],
) (*connect.Response[companyv1.SetCompanyEnabledResponse], error) {
	id := req.Msg.GetId()
	if err := api.CheckID("id", id); err != nil {
		return nil, err
	}
	err := s.db.SetCompanyEnabled(ctx, id, req.Msg.GetEnabled())
	company, err := s.changed(ctx, "set company enabled", id, err)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&companyv1.SetCompanyEnabledResponse{Company: company}), nil
}

func (s *service) SetCompanyMaturity(
	ctx context.Context,
	req *connect.Request[companyv1.SetCompanyMaturityRequest],
) (*connect.Response[companyv1.SetCompanyMaturityResponse], error) {
	id, maturity := req.Msg.GetId(), req.Msg.GetMaturity()
	if err := api.CheckID("id", id); err != nil {
		return nil, err
	}
	if maturity != "" && !rules.ValidCategoryValue(rulesv1.CategoryDimension_CATEGORY_DIMENSION_MATURITY, maturity) {
		return nil, api.Invalid("maturity must be startup, scale-up, established, old-school or empty")
	}
	err := s.db.SetCompanyMaturity(ctx, id, maturity)
	company, err := s.changed(ctx, "set company maturity", id, err)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&companyv1.SetCompanyMaturityResponse{Company: company}), nil
}

// The Polls of all Companies start over this time, so that they do not all
// wait for the job board hosts at once.
const pollSpread = 3 * time.Minute

func (s *service) PollCompany(
	ctx context.Context,
	req *connect.Request[companyv1.PollCompanyRequest],
) (*connect.Response[companyv1.PollCompanyResponse], error) {
	id := req.Msg.GetId()
	if err := api.CheckID("id", id); err != nil {
		return nil, err
	}
	company, err := s.db.GetCompany(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no company has this id"))
	}
	if err != nil {
		return nil, api.Internal(ctx, "poll company", err)
	}
	if !company.Enabled {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("this company is disabled"))
	}
	now := time.Now()
	added, err := queue.PollNow(ctx, s.db, id, now, now)
	if err != nil {
		return nil, api.Internal(ctx, "poll company", err)
	}
	res := &companyv1.PollCompanyResponse{}
	if added {
		res.Queued = 1
	}
	return connect.NewResponse(res), nil
}

func (s *service) PollAllCompanies(
	ctx context.Context,
	_ *connect.Request[companyv1.PollAllCompaniesRequest],
) (*connect.Response[companyv1.PollAllCompaniesResponse], error) {
	companies, err := s.db.ListCompanies(ctx)
	if err != nil {
		return nil, api.Internal(ctx, "poll all companies", err)
	}
	companies = slices.DeleteFunc(companies, func(c store.Company) bool { return !c.Enabled })
	now := time.Now()
	res := &companyv1.PollAllCompaniesResponse{}
	for i, c := range companies {
		runAfter := now.Add(pollSpread * time.Duration(i) / time.Duration(len(companies)))
		added, err := queue.PollNow(ctx, s.db, c.ID, runAfter, now)
		if err != nil {
			return nil, api.Internal(ctx, "poll all companies", err)
		}
		if added {
			res.Queued++
		}
	}
	return connect.NewResponse(res), nil
}

// changed reads back a Company after a write that returned writeErr.
func (s *service) changed(ctx context.Context, doing string, id int64, writeErr error) (*companyv1.Company, error) {
	if errors.Is(writeErr, store.ErrNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no company has this id"))
	}
	if writeErr != nil {
		return nil, api.Internal(ctx, doing, writeErr)
	}
	company, err := s.db.GetCompany(ctx, id)
	if err != nil {
		return nil, api.Internal(ctx, doing, err)
	}
	statuses, err := s.db.PollStatuses(ctx)
	if err != nil {
		return nil, api.Internal(ctx, doing, err)
	}
	out := toProto(company)
	if status, ok := statuses[id]; ok {
		out.PollStatus = pollStatus(status)
	}
	return out, nil
}

func pollStatus(p store.PollStatus) *companyv1.PollStatus {
	return &companyv1.PollStatus{
		LastPollTime:        api.Timestamp(p.LastPoll),
		LastSuccessTime:     api.Timestamp(p.LastSuccess),
		LastError:           api.ErrorText(p.LastError),
		ConsecutiveFailures: int32(p.ConsecutiveFailures), //nolint:gosec // A Poll runs hours apart.
		LastJobCount:        int32(p.LastJobCount),        //nolint:gosec // The response size cap keeps the count far below the limit.
	}
}

var atsKinds = map[store.ATSKind]companyv1.AtsKind{
	store.Greenhouse:      companyv1.AtsKind_ATS_KIND_GREENHOUSE,
	store.Lever:           companyv1.AtsKind_ATS_KIND_LEVER,
	store.Ashby:           companyv1.AtsKind_ATS_KIND_ASHBY,
	store.Personio:        companyv1.AtsKind_ATS_KIND_PERSONIO,
	store.Workable:        companyv1.AtsKind_ATS_KIND_WORKABLE,
	store.SmartRecruiters: companyv1.AtsKind_ATS_KIND_SMARTRECRUITERS,
	store.Teamtailor:      companyv1.AtsKind_ATS_KIND_TEAMTAILOR,
	store.Careers:         companyv1.AtsKind_ATS_KIND_CAREERS,
}

func toProto(c store.Company) *companyv1.Company {
	return &companyv1.Company{
		Id:       c.ID,
		Name:     c.Name,
		AtsKind:  atsKinds[c.ATSKind],
		Slug:     c.Slug,
		Enabled:  c.Enabled,
		Maturity: c.Maturity,
	}
}
