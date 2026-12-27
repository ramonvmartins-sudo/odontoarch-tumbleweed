-- +goose Up

-- bracket_trigger passou a cobrir também o gatilho de "manutenção" (não só
-- status de bracket), então o nome genérico auto_trigger descreve melhor.
ALTER TABLE procedures RENAME COLUMN bracket_trigger TO auto_trigger;

-- +goose Down

ALTER TABLE procedures RENAME COLUMN auto_trigger TO bracket_trigger;
