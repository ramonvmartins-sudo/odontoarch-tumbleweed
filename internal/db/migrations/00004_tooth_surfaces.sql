-- +goose Up

-- Permite marcar status por face do dente (oclusal, mesial, distal,
-- vestibular, lingual) em vez de só o dente inteiro — '' segue significando
-- "dente inteiro" (usado pelo status ausente, que não faz sentido por face).
ALTER TABLE chart_entries ADD COLUMN surface TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE chart_entries DROP COLUMN surface;
