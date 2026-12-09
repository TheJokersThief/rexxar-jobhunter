-- name: UpsertJobOverride :exec
INSERT INTO job_overrides (job_id, ignored, work_mode)
VALUES (sqlc.arg(job_id), sqlc.arg(ignored), sqlc.arg(work_mode))
ON CONFLICT (job_id) DO UPDATE SET ignored = excluded.ignored, work_mode = excluded.work_mode;

-- name: GetJobOverride :one
SELECT * FROM job_overrides WHERE job_id = sqlc.arg(job_id);

-- name: DismissRedFlag :exec
INSERT INTO job_dismissed_red_flags (job_id, flag_id)
VALUES (sqlc.arg(job_id), sqlc.arg(flag_id))
ON CONFLICT (job_id, flag_id) DO NOTHING;

-- name: ListDismissedRedFlags :many
SELECT flag_id FROM job_dismissed_red_flags WHERE job_id = sqlc.arg(job_id) ORDER BY flag_id;
