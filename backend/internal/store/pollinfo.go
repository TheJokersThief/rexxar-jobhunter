package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// PollInfo is what a poll handler needs to judge a result: how many Jobs are
// Open and how the last Poll went.
type PollInfo struct {
	OpenJobs            int
	ConsecutiveFailures int
	LastError           string
}

// PollInfo returns the info for a Company. A Company that was never polled has
// zero failures and no error. It returns ErrNotFound for an unknown id.
func (s *Store) PollInfo(ctx context.Context, companyID int64) (PollInfo, error) {
	var p PollInfo
	err := s.conn.QueryRowContext(ctx,
		`SELECT
		   (SELECT COUNT(*) FROM jobs WHERE company_id = c.id AND state = 'open'),
		   COALESCE(ps.consecutive_failures, 0),
		   COALESCE(ps.last_error, '')
		 FROM companies c
		 LEFT JOIN company_poll_status ps ON ps.company_id = c.id
		 WHERE c.id = ?`, companyID).
		Scan(&p.OpenJobs, &p.ConsecutiveFailures, &p.LastError)
	if errors.Is(err, sql.ErrNoRows) {
		return PollInfo{}, ErrNotFound
	}
	if err != nil {
		return PollInfo{}, fmt.Errorf("get poll info: %w", err)
	}
	return p, nil
}
