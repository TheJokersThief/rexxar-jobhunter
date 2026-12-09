-- +goose Up
CREATE TABLE job_details (
  job_id            INTEGER PRIMARY KEY REFERENCES jobs (id),
  source_updated_at TEXT NOT NULL,
  payload           BLOB NOT NULL,
  fetched_at        TEXT NOT NULL
);

-- +goose Down
DROP TABLE job_details;
