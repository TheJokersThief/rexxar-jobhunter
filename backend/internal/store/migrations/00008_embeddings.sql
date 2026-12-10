-- +goose Up
-- One vector for each embedded Job. The vector holds little-endian float32
-- values of length one. source_hash identifies the text that it was made from.
CREATE TABLE job_embeddings (
  job_id      INTEGER PRIMARY KEY REFERENCES jobs (id),
  model       TEXT NOT NULL,
  dimension   INTEGER NOT NULL,
  vector      BLOB NOT NULL,
  source_hash TEXT NOT NULL,
  -- The text of the Job changed after the vector was made.
  stale       INTEGER NOT NULL DEFAULT 0
);

-- The Jobs that the user marked as interesting.
CREATE TABLE job_stars (
  job_id INTEGER PRIMARY KEY REFERENCES jobs (id)
);

-- +goose StatementBegin
CREATE TRIGGER job_embeddings_stale AFTER UPDATE ON jobs
WHEN old.title IS NOT new.title OR old.department IS NOT new.department OR old.description IS NOT new.description
BEGIN
  UPDATE job_embeddings SET stale = 1 WHERE job_id = new.id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_embeddings_insert AFTER INSERT ON job_embeddings
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_embeddings_update AFTER UPDATE ON job_embeddings
WHEN old.vector IS NOT new.vector OR old.model IS NOT new.model
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_stars_insert AFTER INSERT ON job_stars
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_stars_delete AFTER DELETE ON job_stars
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER data_version_job_stars_delete;
DROP TRIGGER data_version_job_stars_insert;
DROP TRIGGER data_version_job_embeddings_update;
DROP TRIGGER data_version_job_embeddings_insert;
DROP TRIGGER job_embeddings_stale;
DROP TABLE job_stars;
DROP TABLE job_embeddings;
