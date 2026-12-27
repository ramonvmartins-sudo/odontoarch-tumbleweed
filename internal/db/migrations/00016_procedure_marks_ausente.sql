-- +goose Up

-- Permite marcar um procedimento (ex: Extração) para que, ao ser concluído
-- num dente específico, o dente seja automaticamente marcado como ausente no
-- odontograma — ver handleTreatmentItemComplete.
ALTER TABLE procedures ADD COLUMN marks_tooth_ausente INTEGER NOT NULL DEFAULT 0;

-- +goose Down

ALTER TABLE procedures DROP COLUMN marks_tooth_ausente;
