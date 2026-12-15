package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/rules"
)

// ListedJob is a Job with its effective values, as a list shows it. It has no
// description.
type ListedJob struct {
	ID             int64
	CompanyID      int64
	CompanyName    string
	Title          string
	URL            string
	Department     string
	Locations      []string // as the board wrote them
	SalaryMin      *int64
	SalaryMax      *int64
	SalaryCurrency string
	EmploymentType string
	FirstSeen      time.Time
	// AgeBasis is when the board created the Job, or FirstSeen when the board
	// does not say.
	AgeBasis time.Time
	// WorkMode is "onsite", "hybrid", "remote" or "unknown".
	WorkMode string
	// RedFlags holds the flags that the user did not dismiss.
	RedFlags        []RedFlag
	Closed          bool
	Ignored         bool
	CompanyDisabled bool
	Starred         bool
	Applied         bool
	// Fit is from the stored Assessment, or empty.
	Fit string
}

// JobFilter says which of the Jobs that are hidden by default to include.
type JobFilter struct {
	Closed            bool
	Ignored           bool
	DisabledCompanies bool
	// ID keeps only the Job with this id. Zero keeps every Job.
	ID int64
}

// args gives the parameters of jobFilter.
func (f JobFilter) args() []any {
	first, last := f.ID, f.ID
	if f.ID == 0 {
		last = math.MaxInt64
	}
	return []any{f.Closed, f.Ignored, f.DisabledCompanies, first, last}
}

// sourceRank puts the sources of a value in order of trust: the board, an LLM
// that is at least 80% sure, the keywords, then an LLM that is less sure. A
// candidate of the table job_attributes AS a.
const sourceRank = `CASE
	WHEN a.source = 'ats' THEN 0
	WHEN a.source = 'llm' AND a.confidence >= 0.8 THEN 1
	WHEN a.source = 'keyword' THEN 2
	ELSE 3 END`

// The user's override wins over every source.
const effectiveWorkMode = `COALESCE(NULLIF(o.work_mode, ''), (
	SELECT a.value FROM job_attributes a WHERE a.job_id = j.id AND a.dimension = 'work_mode'
	ORDER BY ` + sourceRank + ` LIMIT 1
), 'unknown')`

const jobTables = ` FROM jobs j
	JOIN companies c ON c.id = j.company_id
	LEFT JOIN job_overrides o ON o.job_id = j.id `

// A careers Job has no title and no text until the normalizer saves its detail,
// so there is nothing to show or to assess before that. Reads companies AS c
// and jobs AS j.
const hasDetail = `(c.ats_kind <> 'careers' OR j.normalizer_version > 0)`

// ReviveDetails puts back the dead detail items of the open Jobs of a Company
// that have no detail to show. A refusal can use up all attempts, so those, whose
// error is blocked or a rate limit, get all of them again. Other failures get one
// more. An item that failed with an error that starts with skip stays dead.
func (s *Store) ReviveDetails(ctx context.Context, companyID int64, blocked, skip string, now time.Time) error {
	_, err := s.conn.ExecContext(ctx,
		`UPDATE work_items SET status = 'queued', run_after = ?1, lease_expires_at = NULL,
		   attempts = CASE WHEN instr(last_error, 'rate limited') > 0 OR instr(last_error, ?4) > 0 THEN 0 ELSE max_attempts - 1 END
		 WHERE kind = 'detail' AND status = 'dead' AND instr(last_error, ?2) <> 1
		   AND json_extract(payload, '$.job_id') IN (SELECT id FROM jobs
		     WHERE company_id = ?3 AND state = 'open' AND normalizer_version = 0)`,
		formatTime(now), skip, companyID, blocked)
	if err != nil {
		return fmt.Errorf("revive details: %w", err)
	}
	return nil
}

// The parameters are those that JobFilter.args gives.
const jobFilter = ` WHERE (?1 OR j.state = 'open')
	AND (?2 OR COALESCE(o.ignored, 0) = 0)
	AND (?3 OR c.enabled = 1)
	AND j.id BETWEEN ?4 AND ?5
	AND ` + hasDetail + ` `

// DataVersion returns a number that moves when anything that a Job list shows
// changes.
func (s *Store) DataVersion(ctx context.Context) (int64, error) {
	var v int64
	if err := s.conn.QueryRowContext(ctx, `SELECT version FROM data_version`).Scan(&v); err != nil {
		return 0, fmt.Errorf("data version: %w", err)
	}
	return v, nil
}

// JobsSeenAfter returns the ids of the Jobs first seen after since.
func (s *Store) JobsSeenAfter(ctx context.Context, since time.Time) (map[int64]bool, error) {
	out := map[int64]bool{}
	// Stored times have one format, so they compare as text.
	err := s.each(ctx, `SELECT id FROM jobs WHERE first_seen_at > ?`, []any{formatTime(since)},
		func(rows *sql.Rows) error {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out[id] = true
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("jobs seen after: %w", err)
	}
	return out, nil
}

// NewestFirstSeen returns the latest time that a Job was first seen, or zero
// when there is no Job.
func (s *Store) NewestFirstSeen(ctx context.Context) (time.Time, error) {
	var at string
	err := s.conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(j.first_seen_at), '') FROM jobs j
		JOIN companies c ON c.id = j.company_id WHERE `+hasDetail).Scan(&at)
	if err != nil {
		return time.Time{}, fmt.Errorf("newest first seen: %w", err)
	}
	if at == "" {
		return time.Time{}, nil
	}
	return parseTime(at)
}

// ScoringJobs returns what the Rules read of every Job that passes the filter,
// in no particular order. It runs one query for the Jobs, one for their
// locations and one for their Red Flags.
func (s *Store) ScoringJobs(ctx context.Context, f JobFilter) ([]rules.Job, error) {
	args := f.args()
	var out []rules.Job
	index := map[int64]int{}
	err := s.each(ctx, `SELECT j.id, j.title, j.salary_min, j.salary_max, j.salary_currency, j.salary_period,
		j.employment_type, c.maturity, COALESCE(j.board_created_at, j.first_seen_at), `+effectiveWorkMode+
		jobTables+jobFilter, args, func(rows *sql.Rows) error {
		var j rules.Job
		var ageBasis string
		if err := rows.Scan(&j.ID, &j.Title, &j.SalaryMin, &j.SalaryMax, &j.SalaryCurrency, &j.SalaryPeriod,
			&j.EmploymentType, &j.Maturity, &ageBasis, &j.WorkMode); err != nil {
			return err
		}
		var err error
		if j.AgeBasis, err = parseTime(ageBasis); err != nil {
			return err
		}
		index[j.ID] = len(out)
		out = append(out, j)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scoring jobs: %w", err)
	}
	// A Job that a Poll adds between the queries is not in the index.
	err = s.each(ctx, `SELECT l.job_id, l.raw, l.country, l.city`+jobTables+
		`JOIN job_locations l ON l.job_id = j.id`+jobFilter+`ORDER BY l.job_id, l.position`,
		args, func(rows *sql.Rows) error {
			var id int64
			var l rules.Location
			if err := rows.Scan(&id, &l.Raw, &l.Country, &l.City); err != nil {
				return err
			}
			if i, ok := index[id]; ok {
				out[i].Locations = append(out[i].Locations, l)
			}
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("scoring locations: %w", err)
	}
	err = s.each(ctx, `SELECT f.job_id, f.flag_id, f.severity, d.flag_id IS NOT NULL`+jobTables+
		`JOIN job_red_flags f ON f.job_id = j.id
		 LEFT JOIN job_dismissed_red_flags d ON d.job_id = f.job_id AND d.flag_id = f.flag_id`+jobFilter,
		args, func(rows *sql.Rows) error {
			var id int64
			var flag rules.RedFlag
			if err := rows.Scan(&id, &flag.ID, &flag.Severity, &flag.Dismissed); err != nil {
				return err
			}
			if i, ok := index[id]; ok {
				out[i].RedFlags = append(out[i].RedFlags, flag)
			}
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("scoring red flags: %w", err)
	}
	return out, nil
}

// JobsByID returns the Jobs with these ids, in the order of ids. It leaves out
// an id that no Job has. ids is at most a page long.
func (s *Store) JobsByID(ctx context.Context, ids []int64) ([]ListedJob, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	in := ` (?` + strings.Repeat(", ?", len(ids)-1) + `) `
	byID := make(map[int64]*ListedJob, len(ids))
	err := s.each(ctx, `SELECT j.id, j.company_id, c.name, j.title, j.url, j.department,
		j.salary_min, j.salary_max, j.salary_currency, j.employment_type, j.first_seen_at,
		COALESCE(j.board_created_at, j.first_seen_at), `+effectiveWorkMode+`,
		j.state = 'closed', COALESCE(o.ignored, 0), c.enabled = 0,
		EXISTS (SELECT 1 FROM job_stars s WHERE s.job_id = j.id),
		EXISTS (SELECT 1 FROM job_applied ap WHERE ap.job_id = j.id),
		COALESCE((SELECT a.fit FROM assessments a WHERE a.job_id = j.id), '')`+jobTables+`WHERE j.id IN`+in,
		args, func(rows *sql.Rows) error {
			var j ListedJob
			var firstSeen, ageBasis string
			if err := rows.Scan(&j.ID, &j.CompanyID, &j.CompanyName, &j.Title, &j.URL, &j.Department,
				&j.SalaryMin, &j.SalaryMax, &j.SalaryCurrency, &j.EmploymentType, &firstSeen, &ageBasis,
				&j.WorkMode, &j.Closed, &j.Ignored, &j.CompanyDisabled, &j.Starred, &j.Applied, &j.Fit); err != nil {
				return err
			}
			var err error
			if j.FirstSeen, err = parseTime(firstSeen); err != nil {
				return err
			}
			if j.AgeBasis, err = parseTime(ageBasis); err != nil {
				return err
			}
			byID[j.ID] = &j
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("jobs by id: %w", err)
	}
	err = s.each(ctx, `SELECT job_id, raw FROM job_locations WHERE job_id IN`+in+`ORDER BY job_id, position`,
		args, func(rows *sql.Rows) error {
			var id int64
			var raw string
			if err := rows.Scan(&id, &raw); err != nil {
				return err
			}
			if j := byID[id]; j != nil {
				j.Locations = append(j.Locations, raw)
			}
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("jobs by id: %w", err)
	}
	flags, err := s.shownRedFlags(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]ListedJob, 0, len(byID))
	for _, id := range ids {
		if j := byID[id]; j != nil {
			j.RedFlags = flags[id]
			out = append(out, *j)
		}
	}
	return out, nil
}

// each runs a query and calls scan for each of its rows.
func (s *Store) each(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error {
	// The callers build query from constants, and its values are arguments.
	rows, err := s.conn.QueryContext(ctx, query, args...) //nolint:gosec
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
