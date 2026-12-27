-- +goose Up

-- Permite ter um procedimento de gatilho automático por arcada (ex: duas
-- colagens de bracket, uma pra arcada superior e outra pra inferior) — vazio
-- continua significando "vale pra qualquer arcada", como antes.
ALTER TABLE procedures ADD COLUMN trigger_arch TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE procedures DROP COLUMN trigger_arch;
