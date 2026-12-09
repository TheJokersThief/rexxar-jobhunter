-- name: InsertSnapshot :execrows
INSERT INTO snapshots (job_id, content_hash, payload, fetched_at)
SELECT sqlc.arg(job_id), sqlc.arg(content_hash), sqlc.arg(payload), sqlc.arg(fetched_at)
WHERE sqlc.arg(content_hash) IS NOT (
  SELECT content_hash FROM snapshots WHERE job_id = sqlc.arg(job_id) ORDER BY id DESC LIMIT 1
);

-- name: GetLatestSnapshot :one
SELECT * FROM snapshots WHERE job_id = sqlc.arg(job_id) ORDER BY id DESC LIMIT 1;
