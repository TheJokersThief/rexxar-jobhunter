package store

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
)

// EmbedKind is the kind of the work item that embeds one Job.
const EmbedKind = "embed"

// A failure that made an item dead can be over after this time, and the Job or
// the model can be different.
const embedRevival = 24 * time.Hour

// EmbedInput is what the embedder reads of one Job.
type EmbedInput struct {
	CompanyID   int64
	Title       string
	Department  string
	Description string
	// Model and SourceHash describe the stored vector. They are empty when the
	// Job has none.
	Model      string
	SourceHash string
}

// EmbedInput returns the input of one Job, or ErrNotFound.
func (s *Store) EmbedInput(ctx context.Context, jobID int64) (EmbedInput, error) {
	var in EmbedInput
	err := s.conn.QueryRowContext(ctx,
		`SELECT j.company_id, j.title, j.department, j.description,
		   COALESCE(e.model, ''), COALESCE(e.source_hash, '')
		 FROM jobs j LEFT JOIN job_embeddings e ON e.job_id = j.id WHERE j.id = ?`, jobID).
		Scan(&in.CompanyID, &in.Title, &in.Department, &in.Description, &in.Model, &in.SourceHash)
	if errors.Is(err, sql.ErrNoRows) {
		return EmbedInput{}, ErrNotFound
	}
	if err != nil {
		return EmbedInput{}, fmt.Errorf("embed input: %w", err)
	}
	return in, nil
}

// CompanyDescriptions returns the descriptions of the Open Jobs of a Company.
func (s *Store) CompanyDescriptions(ctx context.Context, companyID int64) ([]string, error) {
	var out []string
	err := s.each(ctx, `SELECT description FROM jobs WHERE company_id = ? AND state = 'open' AND description <> ''`,
		[]any{companyID}, func(rows *sql.Rows) error {
			var d string
			if err := rows.Scan(&d); err != nil {
				return err
			}
			out = append(out, d)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("company descriptions: %w", err)
	}
	return out, nil
}

// QueueEmbeds queues an item for each Open or starred Job that has text and
// has no vector of model, or a stale one. A Job with a waiting item is skipped,
// and so is one whose item died less than a day ago. It returns the number of
// items that it queued.
func (s *Store) QueueEmbeds(ctx context.Context, model string, now time.Time) (int, error) {
	at := formatTime(now)
	res, err := s.conn.ExecContext(ctx,
		`INSERT INTO work_items (kind, payload, run_after, dedupe_key, created_at)
		 SELECT ?, '{"job_id":' || j.id || '}', ?, 'embed:' || j.id, ?
		 FROM jobs j LEFT JOIN job_embeddings e ON e.job_id = j.id
		 WHERE (j.state = 'open' OR j.id IN (SELECT job_id FROM job_stars))
		   AND (j.title <> '' OR j.description <> '')
		   AND (e.job_id IS NULL OR e.stale = 1 OR e.model <> ?)
		 ON CONFLICT (dedupe_key) DO UPDATE SET status = 'queued', attempts = 0,
		   run_after = excluded.run_after, lease_expires_at = NULL
		 WHERE work_items.status = 'dead' AND work_items.run_after <= ?`,
		EmbedKind, at, at, model, formatTime(now.Add(-embedRevival)))
	if err != nil {
		return 0, fmt.Errorf("queue embeds: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("queue embeds: %w", err)
	}
	return int(n), nil
}

// DropEmbeds removes the items that nothing runs while embeddings are off, so
// that they do not count as waiting or failed work. QueueEmbeds makes them
// again.
func (s *Store) DropEmbeds(ctx context.Context) error {
	if _, err := s.conn.ExecContext(ctx,
		`DELETE FROM work_items WHERE kind = ? AND status <> 'done'`, EmbedKind); err != nil {
		return fmt.Errorf("drop embeds: %w", err)
	}
	return nil
}

// SaveEmbedding stores the vector that was made from in. The vector is stale
// at once when the text of the Job changed since in was read.
func (s *Store) SaveEmbedding(ctx context.Context, jobID int64, model, sourceHash string, in EmbedInput, vector []float32) error {
	_, err := s.conn.ExecContext(ctx,
		`INSERT INTO job_embeddings (job_id, model, dimension, vector, source_hash, stale)
		 SELECT id, ?, ?, ?, ?, NOT (title = ? AND department = ? AND description = ?)
		 FROM jobs WHERE id = ?
		 ON CONFLICT (job_id) DO UPDATE SET model = excluded.model, dimension = excluded.dimension,
		   vector = excluded.vector, source_hash = excluded.source_hash, stale = excluded.stale`,
		model, len(vector), encodeVector(vector), sourceHash, in.Title, in.Department, in.Description, jobID)
	if err != nil {
		return fmt.Errorf("save embedding: %w", err)
	}
	return nil
}

// MarkEmbeddingCurrent records that the vector of a Job still matches its text.
func (s *Store) MarkEmbeddingCurrent(ctx context.Context, jobID int64) error {
	if _, err := s.conn.ExecContext(ctx, `UPDATE job_embeddings SET stale = 0 WHERE job_id = ?`, jobID); err != nil {
		return fmt.Errorf("mark embedding current: %w", err)
	}
	return nil
}

// Vector returns the vector of a Job, or ErrNotFound when model made none.
func (s *Store) Vector(ctx context.Context, model string, jobID int64) ([]float32, error) {
	var blob []byte
	err := s.conn.QueryRowContext(ctx,
		`SELECT vector FROM job_embeddings WHERE job_id = ? AND model = ?`, jobID, model).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("vector: %w", err)
	}
	return decodeVector(blob), nil
}

// EachVector calls visit with the vector of every Job that passes the filter
// and has one of model.
func (s *Store) EachVector(ctx context.Context, model string, f JobFilter, visit func(jobID int64, vector []float32)) error {
	err := s.each(ctx, `SELECT j.id, e.vector`+jobTables+
		`JOIN job_embeddings e ON e.job_id = j.id AND e.model = ?4`+jobFilter,
		[]any{f.Closed, f.Ignored, f.DisabledCompanies, model}, func(rows *sql.Rows) error {
			var id int64
			var blob []byte
			if err := rows.Scan(&id, &blob); err != nil {
				return err
			}
			visit(id, decodeVector(blob))
			return nil
		})
	if err != nil {
		return fmt.Errorf("each vector: %w", err)
	}
	return nil
}

// StarredVectors returns the number of starred Jobs and the vectors that model
// made of them.
func (s *Store) StarredVectors(ctx context.Context, model string) (int, [][]float32, error) {
	var stars int
	var out [][]float32
	err := s.each(ctx, `SELECT e.vector FROM job_stars s
		LEFT JOIN job_embeddings e ON e.job_id = s.job_id AND e.model = ?`,
		[]any{model}, func(rows *sql.Rows) error {
			var blob []byte
			if err := rows.Scan(&blob); err != nil {
				return err
			}
			stars++
			if blob != nil {
				out = append(out, decodeVector(blob))
			}
			return nil
		})
	if err != nil {
		return 0, nil, fmt.Errorf("starred vectors: %w", err)
	}
	return stars, out, nil
}

// SetJobStarred marks a Job as interesting, or removes the mark. A Job that is
// already starred keeps the time of its star.
func (s *Store) SetJobStarred(ctx context.Context, jobID int64, starred bool, at time.Time) error {
	query, args := `DELETE FROM job_stars WHERE job_id = ?`, []any{jobID}
	if starred {
		query = `INSERT INTO job_stars (job_id, starred_at) VALUES (?, ?) ON CONFLICT (job_id) DO NOTHING`
		args = append(args, formatTime(at))
	}
	if _, err := s.conn.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("set job starred: %w", err)
	}
	return nil
}

// StarTimes returns the starred Jobs, each with the time of its star. The time
// is zero for a star that has none.
func (s *Store) StarTimes(ctx context.Context) (map[int64]time.Time, error) {
	out := map[int64]time.Time{}
	err := s.each(ctx, `SELECT job_id, starred_at FROM job_stars`, nil, func(rows *sql.Rows) error {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			return err
		}
		var t time.Time
		if at != "" {
			var err error
			if t, err = parseTime(at); err != nil {
				return err
			}
		}
		out[id] = t
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("star times: %w", err)
	}
	return out, nil
}

func encodeVector(v []float32) []byte {
	out := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(x))
	}
	return out
}

func decodeVector(b []byte) []float32 {
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}
