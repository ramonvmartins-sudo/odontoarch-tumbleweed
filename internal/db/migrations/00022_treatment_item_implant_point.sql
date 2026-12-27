-- +goose Up

-- Guarda o ponto de mini-implante (quando o item foi orçado a partir da tela
-- de mini-implante, ver ProntuarioOdontograma.stageImplant) para que ao
-- concluir o item o ponto seja marcado automaticamente como "colocado" no
-- odontograma — mesmo padrão de tooth_number/surface para dentes.
ALTER TABLE treatment_items ADD COLUMN implant_point_id TEXT NULL;

-- +goose Down

ALTER TABLE treatment_items DROP COLUMN implant_point_id;
