-- +goose Up

-- Data (YYYY-MM-DD) em que o orçamento foi originalmente feito, usada para
-- migrar orçamentos da solução antiga. NULL significa orçamento não retroativo.
ALTER TABLE treatment_plans ADD COLUMN retroactive_date TEXT;

-- +goose Down

ALTER TABLE treatment_plans DROP COLUMN retroactive_date;
