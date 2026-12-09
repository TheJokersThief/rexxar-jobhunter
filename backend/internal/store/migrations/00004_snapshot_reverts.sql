-- +goose Up
-- A posting can return to earlier content, so a hash may repeat within a Job.
-- SQLite cannot drop a table constraint, so the table is rebuilt. No table
-- references snapshots, so foreign key enforcement can stay on.
CREATE TABLE snapshots_new (
  id           INTEGER PRIMARY KEY,
  job_id       INTEGER NOT NULL REFERENCES jobs (id),
  content_hash TEXT NOT NULL,
  payload      BLOB NOT NULL,
  fetched_at   TEXT NOT NULL
);
INSERT INTO snapshots_new (id, job_id, content_hash, payload, fetched_at)
SELECT id, job_id, content_hash, payload, fetched_at FROM snapshots;
DROP TABLE snapshots;
ALTER TABLE snapshots_new RENAME TO snapshots;
CREATE INDEX snapshots_job_id_idx ON snapshots (job_id, id);

-- +goose Down
-- The restored constraint allows one row per hash, so only the newest is kept.
CREATE TABLE snapshots_old (
  id           INTEGER PRIMARY KEY,
  job_id       INTEGER NOT NULL REFERENCES jobs (id),
  content_hash TEXT NOT NULL,
  payload      BLOB NOT NULL,
  fetched_at   TEXT NOT NULL,
  UNIQUE (job_id, content_hash)
);
INSERT INTO snapshots_old (id, job_id, content_hash, payload, fetched_at)
SELECT id, job_id, content_hash, payload, fetched_at FROM snapshots
WHERE id IN (SELECT MAX(id) FROM snapshots GROUP BY job_id, content_hash);
DROP TABLE snapshots;
ALTER TABLE snapshots_old RENAME TO snapshots;
