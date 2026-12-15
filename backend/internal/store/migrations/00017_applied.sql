-- +goose Up
-- The Jobs that the user applied to. A Job leaves the Inbox and the Shortlist
-- once it is here.
CREATE TABLE job_applied (
  job_id     INTEGER PRIMARY KEY REFERENCES jobs (id),
  applied_at TEXT NOT NULL DEFAULT ''
);

-- +goose StatementBegin
CREATE TRIGGER data_version_job_applied_insert AFTER INSERT ON job_applied
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_applied_delete AFTER DELETE ON job_applied
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER data_version_job_applied_delete;
DROP TRIGGER data_version_job_applied_insert;
DROP TABLE job_applied;
