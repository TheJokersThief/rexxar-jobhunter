-- +goose Up
-- When the Job was put on the Shortlist. Empty for a star from before.
ALTER TABLE job_stars ADD COLUMN starred_at TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE job_stars DROP COLUMN starred_at;
