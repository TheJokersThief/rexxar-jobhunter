-- +goose Up
CREATE TABLE companies (
  id                    INTEGER PRIMARY KEY,
  name                  TEXT NOT NULL,
  ats_kind              TEXT NOT NULL CHECK (ats_kind IN ('greenhouse', 'lever', 'ashby')),
  slug                  TEXT NOT NULL,
  enabled               INTEGER NOT NULL DEFAULT 1,
  poll_interval_seconds INTEGER,
  maturity              TEXT NOT NULL DEFAULT '',
  created_at            TEXT NOT NULL,
  UNIQUE (ats_kind, slug)
);

CREATE TABLE company_poll_status (
  company_id           INTEGER PRIMARY KEY REFERENCES companies (id),
  last_poll_at         TEXT,
  last_success_at      TEXT,
  last_error           TEXT NOT NULL DEFAULT '',
  consecutive_failures INTEGER NOT NULL DEFAULT 0,
  last_job_count       INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE jobs (
  id                 INTEGER PRIMARY KEY,
  company_id         INTEGER NOT NULL REFERENCES companies (id),
  external_id        TEXT NOT NULL,
  url                TEXT NOT NULL DEFAULT '',
  state              TEXT NOT NULL CHECK (state IN ('open', 'closed')),
  first_seen_at      TEXT NOT NULL,
  last_seen_at       TEXT NOT NULL,
  closed_at          TEXT,
  content_changed_at TEXT NOT NULL,
  board_created_at   TEXT,
  board_updated_at   TEXT,
  title              TEXT NOT NULL DEFAULT '',
  department         TEXT NOT NULL DEFAULT '',
  team               TEXT NOT NULL DEFAULT '',
  description        TEXT NOT NULL DEFAULT '',
  salary_min         INTEGER,
  salary_max         INTEGER,
  salary_currency    TEXT NOT NULL DEFAULT '',
  salary_period      TEXT NOT NULL DEFAULT '',
  employment_type    TEXT NOT NULL DEFAULT 'unknown',
  normalizer_version INTEGER NOT NULL DEFAULT 0,
  UNIQUE (company_id, external_id)
);

CREATE INDEX jobs_company_state_idx ON jobs (company_id, state);

CREATE TABLE job_locations (
  job_id   INTEGER NOT NULL REFERENCES jobs (id),
  position INTEGER NOT NULL,
  raw      TEXT NOT NULL,
  country  TEXT NOT NULL DEFAULT '',
  region   TEXT NOT NULL DEFAULT '',
  city     TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (job_id, position)
);

CREATE TABLE job_attributes (
  job_id     INTEGER NOT NULL REFERENCES jobs (id),
  dimension  TEXT NOT NULL,
  source     TEXT NOT NULL CHECK (source IN ('ats', 'keyword', 'llm')),
  value      TEXT NOT NULL,
  confidence REAL,
  PRIMARY KEY (job_id, dimension, source)
);

CREATE TABLE job_red_flags (
  job_id   INTEGER NOT NULL REFERENCES jobs (id),
  flag_id  TEXT NOT NULL,
  source   TEXT NOT NULL CHECK (source IN ('rule', 'llm')),
  severity TEXT NOT NULL CHECK (severity IN ('info', 'warn', 'high')),
  reason   TEXT NOT NULL,
  evidence TEXT NOT NULL,
  PRIMARY KEY (job_id, flag_id, source)
);

CREATE TABLE snapshots (
  id           INTEGER PRIMARY KEY,
  job_id       INTEGER NOT NULL REFERENCES jobs (id),
  content_hash TEXT NOT NULL,
  payload      BLOB NOT NULL,
  fetched_at   TEXT NOT NULL,
  UNIQUE (job_id, content_hash)
);

CREATE TABLE job_overrides (
  job_id    INTEGER PRIMARY KEY REFERENCES jobs (id),
  ignored   INTEGER NOT NULL DEFAULT 0,
  work_mode TEXT NOT NULL DEFAULT ''
);

CREATE TABLE job_dismissed_red_flags (
  job_id  INTEGER NOT NULL REFERENCES jobs (id),
  flag_id TEXT NOT NULL,
  PRIMARY KEY (job_id, flag_id)
);

CREATE TABLE work_items (
  id               INTEGER PRIMARY KEY,
  kind             TEXT NOT NULL,
  payload          TEXT NOT NULL,
  status           TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'leased', 'done', 'dead')),
  attempts         INTEGER NOT NULL DEFAULT 0,
  max_attempts     INTEGER NOT NULL DEFAULT 5,
  run_after        TEXT NOT NULL,
  lease_expires_at TEXT,
  last_error       TEXT NOT NULL DEFAULT '',
  dedupe_key       TEXT UNIQUE,
  created_at       TEXT NOT NULL
);

-- +goose Down
DROP TABLE work_items;
DROP TABLE job_dismissed_red_flags;
DROP TABLE job_overrides;
DROP TABLE snapshots;
DROP TABLE job_red_flags;
DROP TABLE job_attributes;
DROP TABLE job_locations;
DROP INDEX jobs_company_state_idx;
DROP TABLE jobs;
DROP TABLE company_poll_status;
DROP TABLE companies;
