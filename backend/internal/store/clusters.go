package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// The number of ids in one query.
const idsPerQuery = 500

// EmbedsWaiting reports whether a Job still waits for a vector of model. A Job
// whose embedding failed does not count, so that it holds nothing up.
func (s *Store) EmbedsWaiting(ctx context.Context, model string) (bool, error) {
	var waiting bool
	err := s.conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM jobs j LEFT JOIN job_embeddings e ON e.job_id = j.id
		 WHERE (j.state = 'open' OR j.id IN (SELECT job_id FROM job_stars))
		   AND (j.title <> '' OR j.description <> '')
		   AND (e.job_id IS NULL OR e.stale = 1 OR e.model <> ?)
		   AND NOT EXISTS (SELECT 1 FROM work_items w WHERE w.dedupe_key = 'embed:' || j.id
		     AND (w.status = 'dead' OR w.last_error <> '')))`, model).Scan(&waiting)
	if err != nil {
		return false, fmt.Errorf("embeds waiting: %w", err)
	}
	return waiting, nil
}

// EmbeddedJobs returns the ids of the Jobs that have a vector of model.
func (s *Store) EmbeddedJobs(ctx context.Context, model string) (map[int64]bool, error) {
	out := map[int64]bool{}
	err := s.each(ctx, `SELECT job_id FROM job_embeddings WHERE model = ?`, []any{model},
		func(rows *sql.Rows) error {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out[id] = true
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("embedded jobs: %w", err)
	}
	return out, nil
}

// EachJobText calls visit with the Company, title and description of each of
// these Jobs. It holds one of them at a time.
func (s *Store) EachJobText(ctx context.Context, ids []int64, visit func(id, company int64, title, description string)) error {
	for chunk := range slices.Chunk(ids, idsPerQuery) {
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		err := s.each(ctx, `SELECT id, company_id, title, description FROM jobs WHERE id IN (?`+
			strings.Repeat(", ?", len(chunk)-1)+`) ORDER BY id`, args, func(rows *sql.Rows) error {
			var id, company int64
			var title, description string
			if err := rows.Scan(&id, &company, &title, &description); err != nil {
				return err
			}
			visit(id, company, title, description)
			return nil
		})
		if err != nil {
			return fmt.Errorf("each job text: %w", err)
		}
	}
	return nil
}
