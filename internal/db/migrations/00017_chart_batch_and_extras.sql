-- +goose Up

-- group_id agrupa entradas do odontograma criadas na mesma ação de "Salvar
-- intervenções" — permite mostrar uma evolução só no histórico em vez de uma
-- linha por face alterada. NULL para entradas antigas / criadas fora do lote.
ALTER TABLE chart_entries ADD COLUMN group_id TEXT NULL;

-- Procedimentos que não são feitos em dente (ex: cirurgia de frênulo
-- lingual) — texto livre, sem número de dente/face associado.
CREATE TABLE general_procedure_notes (
    id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    description TEXT NOT NULL,
    group_id TEXT NULL,
    recorded_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_general_procedure_notes_patient ON general_procedure_notes(patient_id);

-- Pontos fixos de mini-implante ortodôntico (não são dentes, são regiões
-- anatômicas fixas) — histórico de colocado/removido por ponto, mesmo
-- padrão append-only do odontograma.
CREATE TABLE implant_point_entries (
    id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    point_id TEXT NOT NULL,
    status TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    group_id TEXT NULL,
    recorded_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_implant_point_entries_patient ON implant_point_entries(patient_id);

-- +goose Down

DROP TABLE implant_point_entries;
DROP TABLE general_procedure_notes;
ALTER TABLE chart_entries DROP COLUMN group_id;
