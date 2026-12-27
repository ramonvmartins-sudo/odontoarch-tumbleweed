-- +goose Up

-- Guarda a face do dente (mesma convenção de chart_entries.surface — vazio
-- significa dente inteiro) em que o item de tratamento foi orçado, para que
-- ao concluí-lo saibamos exatamente qual face marcar como "tratado" no
-- odontograma (ver handleTreatmentItemComplete).
ALTER TABLE treatment_items ADD COLUMN surface TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE treatment_items DROP COLUMN surface;
