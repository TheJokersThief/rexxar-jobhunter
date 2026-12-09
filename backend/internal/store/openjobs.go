package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// OpenJob is one entry of the Job list. It has no description.
type OpenJob struct {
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
	RedFlags []RedFlag
}

// ListOpenJobs returns the Open Jobs that the user did not ignore, newest first
// by AgeBasis and then by id. limit must be positive.
func (s *Store) ListOpenJobs(ctx context.Context, limit int, offset int64) ([]OpenJob, error) {
	// The page is cut before the join, so that locations do not count against it.
	// Stored times are UTC RFC 3339, so their text order is their time order.
	rows, err := s.conn.QueryContext(ctx,
		`WITH page AS (
		   SELECT j.id, j.company_id, c.name, j.title, j.url, j.department,
		     j.salary_min, j.salary_max, j.salary_currency, j.employment_type, j.first_seen_at,
		     COALESCE(j.board_created_at, j.first_seen_at) AS age_basis,
		     COALESCE(NULLIF(o.work_mode, ''), (
		       SELECT a.value FROM job_attributes a WHERE a.job_id = j.id AND a.dimension = 'work_mode'
		       ORDER BY CASE a.source WHEN 'ats' THEN 0 WHEN 'llm' THEN 1 ELSE 2 END LIMIT 1
		     ), 'unknown') AS work_mode
		   FROM jobs j
		   JOIN companies c ON c.id = j.company_id
		   LEFT JOIN job_overrides o ON o.job_id = j.id
		   WHERE j.state = 'open' AND COALESCE(o.ignored, 0) = 0
		   ORDER BY age_basis DESC, j.id DESC
		   LIMIT ? OFFSET ?
		 )
		 SELECT page.*, l.raw
		 FROM page
		 LEFT JOIN job_locations l ON l.job_id = page.id
		 ORDER BY page.age_basis DESC, page.id DESC, l.position`,
		limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list open jobs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []OpenJob
	for rows.Next() {
		var j OpenJob
		var firstSeen, ageBasis string
		var location sql.NullString
		if err := rows.Scan(&j.ID, &j.CompanyID, &j.CompanyName, &j.Title, &j.URL, &j.Department,
			&j.SalaryMin, &j.SalaryMax, &j.SalaryCurrency, &j.EmploymentType, &firstSeen, &ageBasis,
			&j.WorkMode, &location); err != nil {
			return nil, fmt.Errorf("list open jobs: %w", err)
		}
		// A Job has one row for each location, and the rows are adjacent.
		if len(out) == 0 || out[len(out)-1].ID != j.ID {
			if j.FirstSeen, err = parseTime(firstSeen); err != nil {
				return nil, err
			}
			if j.AgeBasis, err = parseTime(ageBasis); err != nil {
				return nil, err
			}
			out = append(out, j)
		}
		if location.Valid {
			last := &out[len(out)-1]
			last.Locations = append(last.Locations, location.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list open jobs: %w", err)
	}
	ids := make([]int64, len(out))
	for i, j := range out {
		ids[i] = j.ID
	}
	// The rows hold the connection, so they close before the next query.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("list open jobs: %w", err)
	}
	flags, err := s.shownRedFlags(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].RedFlags = flags[out[i].ID]
	}
	return out, nil
}
