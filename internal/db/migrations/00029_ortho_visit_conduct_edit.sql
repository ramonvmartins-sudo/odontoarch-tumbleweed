-- +goose Up
-- Visita ortodôntica: conduta a realizar na próxima sessão (anotada na
-- visita atual) e registro de quem corrigiu a visita por último (errata).
ALTER TABLE ortho_visits ADD COLUMN next_conduct TEXT;
ALTER TABLE ortho_visits ADD COLUMN updated_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE ortho_visits ADD COLUMN updated_at TEXT;

-- +goose Down
ALTER TABLE ortho_visits DROP COLUMN updated_at;
ALTER TABLE ortho_visits DROP COLUMN updated_by;
ALTER TABLE ortho_visits DROP COLUMN next_conduct;
