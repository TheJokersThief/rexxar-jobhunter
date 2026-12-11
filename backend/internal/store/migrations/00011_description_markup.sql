-- +goose Up
ALTER TABLE jobs ADD COLUMN description_markup TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE jobs DROP COLUMN description_markup;
