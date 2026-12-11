-- +goose Up
-- Done items stay in the table, and each idle worker looks for work every
-- second. Without an index that look reads every item.
CREATE INDEX work_items_status ON work_items (status, run_after);

-- +goose Down
DROP INDEX work_items_status;
