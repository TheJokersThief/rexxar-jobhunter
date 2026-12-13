-- name: InsertWorkItem :execrows
INSERT INTO work_items (kind, payload, run_after, dedupe_key, created_at)
VALUES (sqlc.arg(kind), sqlc.arg(payload), sqlc.arg(run_after), sqlc.narg(dedupe_key), sqlc.arg(created_at))
ON CONFLICT (dedupe_key) DO NOTHING;

-- name: ClaimWorkItem :one
-- Detail items go last: a large board queues thousands of them, and each one
-- waits its turn at the board, so they would hold up all other work.
UPDATE work_items
SET status = 'leased',
    attempts = attempts + 1,
    lease_expires_at = ?
WHERE id = (
  SELECT w.id FROM work_items AS w
  WHERE w.kind IN (sqlc.slice('kinds'))
    AND w.run_after <= ?
    AND (w.status = 'queued'
         OR (w.status = 'leased' AND w.lease_expires_at <= ?))
  ORDER BY w.kind = 'detail', w.run_after, w.id
  LIMIT 1
)
RETURNING *;

-- name: CompleteWorkItem :execrows
UPDATE work_items
SET status = 'done', dedupe_key = NULL, lease_expires_at = NULL
WHERE id = sqlc.arg(id);

-- name: FailWorkItem :execrows
UPDATE work_items
SET last_error = sqlc.arg(last_error),
    lease_expires_at = NULL,
    status = CASE WHEN attempts >= max_attempts THEN 'dead' ELSE 'queued' END,
    run_after = sqlc.arg(run_after)
WHERE id = sqlc.arg(id) AND status = 'leased';

-- name: ListDeadWorkItems :many
SELECT * FROM work_items WHERE status = 'dead' ORDER BY id;

-- name: RetryWorkItem :execrows
UPDATE work_items
SET status = 'queued', attempts = 0, run_after = sqlc.arg(run_after), lease_expires_at = NULL
WHERE id = sqlc.arg(id) AND status = 'dead';

-- name: GetWorkItem :one
SELECT * FROM work_items WHERE id = sqlc.arg(id);

-- name: HastenWorkItem :execrows
UPDATE work_items
SET run_after = sqlc.arg(run_after)
WHERE dedupe_key = sqlc.arg(dedupe_key) AND status = 'queued' AND run_after > sqlc.arg(run_after);
