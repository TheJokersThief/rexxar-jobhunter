-- +goose Up
-- Jobs first seen after this time are New under the Rule Set.
ALTER TABLE rule_sets ADD COLUMN last_viewed_at TEXT NOT NULL DEFAULT '';
UPDATE rule_sets SET last_viewed_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now');

-- A counter that moves when anything that a Job list shows changes. Triggers
-- keep it, so that no write can forget it. A cached list is good for one value.
CREATE TABLE data_version (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL
);
INSERT INTO data_version (id, version) VALUES (1, 0);

-- +goose StatementBegin
CREATE TRIGGER data_version_jobs_insert AFTER INSERT ON jobs
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_jobs_update AFTER UPDATE ON jobs
WHEN old.state IS NOT new.state OR old.url IS NOT new.url OR old.title IS NOT new.title OR old.department IS NOT new.department OR old.description IS NOT new.description OR old.salary_min IS NOT new.salary_min OR old.salary_max IS NOT new.salary_max OR old.salary_currency IS NOT new.salary_currency OR old.salary_period IS NOT new.salary_period OR old.employment_type IS NOT new.employment_type OR old.first_seen_at IS NOT new.first_seen_at OR old.board_created_at IS NOT new.board_created_at
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_locations_insert AFTER INSERT ON job_locations
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_locations_update AFTER UPDATE ON job_locations
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_locations_delete AFTER DELETE ON job_locations
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_attributes_insert AFTER INSERT ON job_attributes
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_attributes_update AFTER UPDATE ON job_attributes
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_attributes_delete AFTER DELETE ON job_attributes
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_red_flags_insert AFTER INSERT ON job_red_flags
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_red_flags_update AFTER UPDATE ON job_red_flags
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_red_flags_delete AFTER DELETE ON job_red_flags
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_overrides_insert AFTER INSERT ON job_overrides
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_overrides_update AFTER UPDATE ON job_overrides
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_overrides_delete AFTER DELETE ON job_overrides
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_dismissed_red_flags_insert AFTER INSERT ON job_dismissed_red_flags
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_dismissed_red_flags_update AFTER UPDATE ON job_dismissed_red_flags
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_job_dismissed_red_flags_delete AFTER DELETE ON job_dismissed_red_flags
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER data_version_companies_update AFTER UPDATE ON companies
WHEN old.name IS NOT new.name OR old.enabled IS NOT new.enabled OR old.maturity IS NOT new.maturity
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER data_version_jobs_insert;
DROP TRIGGER data_version_jobs_update;
DROP TRIGGER data_version_job_locations_insert;
DROP TRIGGER data_version_job_locations_update;
DROP TRIGGER data_version_job_locations_delete;
DROP TRIGGER data_version_job_attributes_insert;
DROP TRIGGER data_version_job_attributes_update;
DROP TRIGGER data_version_job_attributes_delete;
DROP TRIGGER data_version_job_red_flags_insert;
DROP TRIGGER data_version_job_red_flags_update;
DROP TRIGGER data_version_job_red_flags_delete;
DROP TRIGGER data_version_job_overrides_insert;
DROP TRIGGER data_version_job_overrides_update;
DROP TRIGGER data_version_job_overrides_delete;
DROP TRIGGER data_version_job_dismissed_red_flags_insert;
DROP TRIGGER data_version_job_dismissed_red_flags_update;
DROP TRIGGER data_version_job_dismissed_red_flags_delete;
DROP TRIGGER data_version_companies_update;
DROP TABLE data_version;
ALTER TABLE rule_sets DROP COLUMN last_viewed_at;
