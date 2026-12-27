-- +goose Up

-- Atalhos persistentes do odontograma que lançam e concluem um procedimento
-- direto, sem passar pela etapa manual de orçamento — aparecem em todos os
-- prontuários (não são por paciente). O nome do botão vem do procedimento
-- vinculado (join com procedures), não é duplicado aqui.
CREATE TABLE quick_actions (
    id             TEXT PRIMARY KEY,
    procedure_id   TEXT NOT NULL REFERENCES procedures(id) ON DELETE CASCADE,
    requires_tooth INTEGER NOT NULL DEFAULT 1,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

-- +goose Down

DROP TABLE quick_actions;
