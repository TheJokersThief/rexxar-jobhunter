-- name: InsertWorkItem :execrows
INSERT INTO work_items (kind, payload, run_after, dedupe_key, created_at)
VALUES (sqlc.arg(kind), sqlc.arg(payload), sqlc.arg(run_after), sqlc.narg(dedupe_key), sqlc.arg(created_at))
ON CONFLICT (dedupe_key) DO NOTHING;
