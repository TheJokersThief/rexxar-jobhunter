package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/gen/db"
)

// ATSKind names the applicant tracking system that hosts a company's job board.
type ATSKind string

// The ATS kinds that the service can poll.
const (
	Greenhouse      ATSKind = "greenhouse"
	Lever           ATSKind = "lever"
	Ashby           ATSKind = "ashby"
	Personio        ATSKind = "personio"
	Workable        ATSKind = "workable"
	SmartRecruiters ATSKind = "smartrecruiters"
	Teamtailor      ATSKind = "teamtailor"
	Careers         ATSKind = "careers"
)

// Company is a job board that the service polls.
type Company struct {
	ID      int64
	Name    string
	ATSKind ATSKind
	Slug    string
	Enabled bool
	// PollIntervalSeconds is 0 when the default interval applies.
	PollIntervalSeconds int64
	Maturity            string
}

// NewCompany holds the fields a caller chooses when it adds a company.
type NewCompany struct {
	Name    string
	ATSKind ATSKind
	Slug    string
}

// CreateCompany adds an enabled company. It returns ErrDuplicate when the
// same ATS kind and slug already exist.
func (s *Store) CreateCompany(ctx context.Context, c NewCompany) (Company, error) {
	return createCompany(ctx, s.queries, c)
}

func createCompany(ctx context.Context, q *db.Queries, c NewCompany) (Company, error) {
	row, err := q.CreateCompany(ctx, db.CreateCompanyParams{
		Name:      c.Name,
		AtsKind:   string(c.ATSKind),
		Slug:      c.Slug,
		Enabled:   1,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Company{}, ErrDuplicate
		}
		return Company{}, fmt.Errorf("create company: %w", err)
	}
	return companyFromRow(row), nil
}

// SeedCompanies adds the companies, enabled, if there is no company yet, and
// returns how many it added. On any error nothing is written.
func (s *Store) SeedCompanies(ctx context.Context, companies []NewCompany) (int, error) {
	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("seed companies: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := s.queries.WithTx(tx)

	existing, err := q.ListCompanies(ctx)
	if err != nil {
		return 0, fmt.Errorf("seed companies: %w", err)
	}
	if len(existing) > 0 {
		return 0, nil
	}
	for _, c := range companies {
		if _, err := createCompany(ctx, q, c); err != nil {
			return 0, fmt.Errorf("seed companies: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("seed companies: %w", err)
	}
	return len(companies), nil
}

// GetCompany returns ErrNotFound when the id is unknown.
func (s *Store) GetCompany(ctx context.Context, id int64) (Company, error) {
	row, err := s.queries.GetCompany(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Company{}, ErrNotFound
	}
	if err != nil {
		return Company{}, fmt.Errorf("get company: %w", err)
	}
	return companyFromRow(row), nil
}

// ListCompanies returns all companies ordered by name.
func (s *Store) ListCompanies(ctx context.Context) ([]Company, error) {
	rows, err := s.queries.ListCompanies(ctx)
	if err != nil {
		return nil, fmt.Errorf("list companies: %w", err)
	}
	out := make([]Company, 0, len(rows))
	for _, row := range rows {
		out = append(out, companyFromRow(row))
	}
	return out, nil
}

// SetCompanyEnabled returns ErrNotFound when the id is unknown.
func (s *Store) SetCompanyEnabled(ctx context.Context, id int64, enabled bool) error {
	var v int64
	if enabled {
		v = 1
	}
	n, err := s.queries.SetCompanyEnabled(ctx, db.SetCompanyEnabledParams{Enabled: v, ID: id})
	if err != nil {
		return fmt.Errorf("set company enabled: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetCompanyMaturity returns ErrNotFound when the id is unknown.
func (s *Store) SetCompanyMaturity(ctx context.Context, id int64, maturity string) error {
	n, err := s.queries.SetCompanyMaturity(ctx, db.SetCompanyMaturityParams{Maturity: maturity, ID: id})
	if err != nil {
		return fmt.Errorf("set company maturity: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func companyFromRow(r db.Company) Company {
	return Company{
		ID:                  r.ID,
		Name:                r.Name,
		ATSKind:             ATSKind(r.AtsKind),
		Slug:                r.Slug,
		Enabled:             r.Enabled != 0,
		PollIntervalSeconds: r.PollIntervalSeconds.Int64,
		Maturity:            r.Maturity,
	}
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
