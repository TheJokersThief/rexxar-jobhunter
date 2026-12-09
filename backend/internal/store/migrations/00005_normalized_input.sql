-- +goose Up
ALTER TABLE jobs ADD COLUMN normalized_input TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE jobs DROP COLUMN normalized_input;
