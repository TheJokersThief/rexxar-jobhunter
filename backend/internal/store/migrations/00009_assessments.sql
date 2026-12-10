-- +goose Up
-- The one Goals document of the user.
CREATE TABLE assessment_goals (
  id    INTEGER PRIMARY KEY CHECK (id = 1),
  goals TEXT NOT NULL
);

-- The latest Assessment of a Job. A failed re-run keeps the values of the last
-- one that succeeded, and its fingerprint.
CREATE TABLE assessments (
  job_id        INTEGER PRIMARY KEY REFERENCES jobs (id),
  failed        INTEGER NOT NULL DEFAULT 0,
  error         TEXT NOT NULL DEFAULT '',
  fit           TEXT NOT NULL DEFAULT '',
  rationale     TEXT NOT NULL DEFAULT '',
  work_mode     TEXT NOT NULL DEFAULT '',
  confidence    REAL NOT NULL DEFAULT 0,
  model         TEXT NOT NULL DEFAULT '',
  -- Identifies the model, prompt, Goals and Job that the result is from.
  fingerprint   TEXT NOT NULL DEFAULT '',
  input_tokens  INTEGER NOT NULL DEFAULT 0,
  output_tokens INTEGER NOT NULL DEFAULT 0,
  assessed_at   TEXT NOT NULL
);

-- The tokens of every call, also of the failed and the replaced ones.
CREATE TABLE assessment_usage (
  id            INTEGER PRIMARY KEY CHECK (id = 1),
  input_tokens  INTEGER NOT NULL,
  output_tokens INTEGER NOT NULL
);

-- +goose Down
DROP TABLE assessment_usage;
DROP TABLE assessments;
DROP TABLE assessment_goals;
