-- +goose Up
CREATE TABLE rule_sets (
  id         INTEGER PRIMARY KEY,
  -- A copy of the name in the document, so that it can be unique.
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  document   TEXT NOT NULL, -- protojson of rexxar.rules.v1.RuleSet
  is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1))
);

CREATE UNIQUE INDEX rule_sets_default_idx ON rule_sets (is_default) WHERE is_default = 1;

-- +goose Down
DROP TABLE rule_sets;
