-- +goose Up

ALTER TABLE procedures ADD COLUMN bracket_trigger TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE procedures DROP COLUMN bracket_trigger;
