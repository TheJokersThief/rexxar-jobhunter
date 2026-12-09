-- name: InsertSnapshot :execrows
INSERT INTO snapshots (job_id, content_hash, payload, fetched_at)
VALUES (sqlc.arg(job_id), sqlc.arg(content_hash), sqlc.arg(payload), sqlc.arg(fetched_at))
ON CONFLICT (job_id, content_hash) DO NOTHING;

-- name: GetLatestSnapshot :one
SELECT * FROM snapshots WHERE job_id = sqlc.arg(job_id) ORDER BY id DESC LIMIT 1;
