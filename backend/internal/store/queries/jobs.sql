-- name: GetJobByExternalID :one
SELECT * FROM jobs WHERE company_id = sqlc.arg(company_id) AND external_id = sqlc.arg(external_id);

-- name: GetJob :one
SELECT * FROM jobs WHERE id = sqlc.arg(id);

-- name: InsertJob :one
INSERT INTO jobs (company_id, external_id, url, state, first_seen_at, last_seen_at, content_changed_at,
                  board_created_at, board_updated_at)
VALUES (sqlc.arg(company_id), sqlc.arg(external_id), sqlc.arg(url), 'open', sqlc.arg(seen_at), sqlc.arg(seen_at),
        sqlc.arg(seen_at), sqlc.narg(board_created_at), sqlc.narg(board_updated_at))
RETURNING *;

-- name: MarkJobSeen :execrows
UPDATE jobs
SET last_seen_at = sqlc.arg(last_seen_at), state = 'open', closed_at = NULL
WHERE id = sqlc.arg(id);

-- name: UpdateJobContentChanged :execrows
UPDATE jobs
SET content_changed_at = sqlc.arg(content_changed_at),
    url = sqlc.arg(url),
    board_created_at = sqlc.narg(board_created_at),
    board_updated_at = sqlc.narg(board_updated_at)
WHERE id = sqlc.arg(id);

-- name: CloseJobsNotSeen :execrows
UPDATE jobs
SET state = 'closed', closed_at = sqlc.arg(closed_at)
WHERE company_id = sqlc.arg(company_id)
  AND state = 'open'
  AND external_id NOT IN (sqlc.slice('seen'));
