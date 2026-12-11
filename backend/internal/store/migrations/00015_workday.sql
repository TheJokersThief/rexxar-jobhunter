-- +goose NO TRANSACTION
-- SQLite cannot change a CHECK constraint, so companies is rebuilt. A rename
-- would quote the name in the schema, so the rows wait in a copy. Other
-- tables refer to companies, so foreign keys are off while it is gone. The pragma has
-- no effect inside a transaction, so this file starts its own. A second run is
-- safe.

-- +goose Up
PRAGMA foreign_keys = OFF;
BEGIN IMMEDIATE;
CREATE TABLE companies_copy AS SELECT * FROM companies;
DROP TABLE companies;
CREATE TABLE companies (
  id                    INTEGER PRIMARY KEY,
  name                  TEXT NOT NULL,
  ats_kind              TEXT NOT NULL CHECK (ats_kind IN ('greenhouse', 'lever', 'ashby', 'personio', 'workable', 'smartrecruiters', 'workday')),
  slug                  TEXT NOT NULL,
  enabled               INTEGER NOT NULL DEFAULT 1,
  poll_interval_seconds INTEGER,
  maturity              TEXT NOT NULL DEFAULT '',
  created_at            TEXT NOT NULL,
  UNIQUE (ats_kind, slug)
);
INSERT INTO companies (id, name, ats_kind, slug, enabled, poll_interval_seconds, maturity, created_at)
SELECT id, name, ats_kind, slug, enabled, poll_interval_seconds, maturity, created_at FROM companies_copy;
DROP TABLE companies_copy;
-- The trigger went away with the old table.
-- +goose StatementBegin
CREATE TRIGGER data_version_companies_update AFTER UPDATE ON companies
WHEN old.name IS NOT new.name OR old.enabled IS NOT new.enabled OR old.maturity IS NOT new.maturity
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd
COMMIT;
PRAGMA foreign_keys = ON;

-- +goose Down
-- This fails while a Workday Company exists, so that no data is lost.
PRAGMA foreign_keys = OFF;
BEGIN IMMEDIATE;
CREATE TABLE companies_copy AS SELECT * FROM companies;
DROP TABLE companies;
CREATE TABLE companies (
  id                    INTEGER PRIMARY KEY,
  name                  TEXT NOT NULL,
  ats_kind              TEXT NOT NULL CHECK (ats_kind IN ('greenhouse', 'lever', 'ashby', 'personio', 'workable', 'smartrecruiters')),
  slug                  TEXT NOT NULL,
  enabled               INTEGER NOT NULL DEFAULT 1,
  poll_interval_seconds INTEGER,
  maturity              TEXT NOT NULL DEFAULT '',
  created_at            TEXT NOT NULL,
  UNIQUE (ats_kind, slug)
);
INSERT INTO companies (id, name, ats_kind, slug, enabled, poll_interval_seconds, maturity, created_at)
SELECT id, name, ats_kind, slug, enabled, poll_interval_seconds, maturity, created_at FROM companies_copy;
DROP TABLE companies_copy;
-- The trigger went away with the old table.
-- +goose StatementBegin
CREATE TRIGGER data_version_companies_update AFTER UPDATE ON companies
WHEN old.name IS NOT new.name OR old.enabled IS NOT new.enabled OR old.maturity IS NOT new.maturity
BEGIN
  UPDATE data_version SET version = version + 1;
END;
-- +goose StatementEnd
COMMIT;
PRAGMA foreign_keys = ON;
