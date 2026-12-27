-- +goose Up

CREATE TABLE ortho_treatments (
    id                  TEXT PRIMARY KEY,
    patient_id          TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    appliance_type      TEXT NOT NULL,
    arch                TEXT NOT NULL DEFAULT 'ambos', -- superior | inferior | ambos
    status              TEXT NOT NULL DEFAULT 'ativo', -- ativo | concluido | interrompido
    start_date          TEXT NOT NULL,
    expected_end_date   TEXT,
    notes               TEXT,
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_ortho_treatments_patient ON ortho_treatments(patient_id);

CREATE TABLE ortho_visits (
    id                  TEXT PRIMARY KEY,
    ortho_treatment_id  TEXT NOT NULL REFERENCES ortho_treatments(id) ON DELETE CASCADE,
    appointment_id      TEXT REFERENCES appointments(id) ON DELETE SET NULL,
    recall_id           TEXT REFERENCES recalls(id) ON DELETE SET NULL,
    visit_date          TEXT NOT NULL,
    upper_wire          TEXT,
    lower_wire          TEXT,
    procedure_type      TEXT,
    notes               TEXT,
    next_visit_weeks    INTEGER,
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_ortho_visits_treatment ON ortho_visits(ortho_treatment_id);

ALTER TABLE chart_entries ADD COLUMN bracket_status TEXT; -- colado | quebrado | removido

ALTER TABLE documents ADD COLUMN phase TEXT NOT NULL DEFAULT ''; -- inicial | meio | final | contencao | '' (geral)

-- +goose Down

ALTER TABLE documents DROP COLUMN phase;
ALTER TABLE chart_entries DROP COLUMN bracket_status;
DROP TABLE ortho_visits;
DROP TABLE ortho_treatments;
