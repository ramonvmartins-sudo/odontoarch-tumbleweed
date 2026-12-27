-- +goose Up

CREATE TABLE app_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE patients (
    id                    TEXT PRIMARY KEY,
    name                  TEXT NOT NULL,
    birth_date            TEXT,
    phone                 TEXT,
    email                 TEXT,
    cpf                   TEXT,
    insurance_type        TEXT NOT NULL DEFAULT 'particular', -- particular | convenio
    insurance_name        TEXT,
    medical_history       TEXT,
    allergies             TEXT,
    alerts                TEXT,
    notes                 TEXT,
    created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_patients_name ON patients(name);

CREATE TABLE appointments (
    id              TEXT PRIMARY KEY,
    patient_id      TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    start_at        TEXT NOT NULL,
    end_at          TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'agendada', -- agendada | confirmada | faltou | concluida | cancelada
    procedure_note  TEXT,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_appointments_patient ON appointments(patient_id);
CREATE INDEX idx_appointments_start_at ON appointments(start_at);

CREATE TABLE chart_entries (
    id              TEXT PRIMARY KEY,
    patient_id      TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    tooth_number    INTEGER NOT NULL,
    status          TEXT NOT NULL, -- higido | tratado | cariado | ausente | planejado
    appointment_id  TEXT REFERENCES appointments(id) ON DELETE SET NULL,
    note            TEXT,
    recorded_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_chart_entries_patient ON chart_entries(patient_id);

CREATE TABLE treatment_plans (
    id          TEXT PRIMARY KEY,
    patient_id  TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    status      TEXT NOT NULL DEFAULT 'planejado', -- planejado | em_andamento | concluido
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_treatment_plans_patient ON treatment_plans(patient_id);

CREATE TABLE treatment_items (
    id                  TEXT PRIMARY KEY,
    treatment_plan_id   TEXT NOT NULL REFERENCES treatment_plans(id) ON DELETE CASCADE,
    tooth_number        INTEGER,
    description         TEXT NOT NULL,
    estimated_cost      INTEGER NOT NULL DEFAULT 0, -- em centavos
    status              TEXT NOT NULL DEFAULT 'planejado', -- planejado | em_andamento | concluido
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_treatment_items_plan ON treatment_items(treatment_plan_id);

CREATE TABLE payments (
    id                  TEXT PRIMARY KEY,
    patient_id          TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    treatment_item_id   TEXT REFERENCES treatment_items(id) ON DELETE SET NULL,
    amount              INTEGER NOT NULL, -- em centavos
    paid_at             TEXT NOT NULL,
    method              TEXT,
    note                TEXT,
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_payments_patient ON payments(patient_id);

CREATE TABLE documents (
    id              TEXT PRIMARY KEY,
    patient_id      TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    file_path       TEXT NOT NULL, -- caminho relativo ao diretorio de dados do app
    original_name   TEXT NOT NULL,
    mime_type       TEXT,
    uploaded_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_documents_patient ON documents(patient_id);

CREATE TABLE recall_types (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    interval_months INTEGER NOT NULL
);

CREATE TABLE recalls (
    id              TEXT PRIMARY KEY,
    patient_id      TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    recall_type_id  TEXT NOT NULL REFERENCES recall_types(id) ON DELETE RESTRICT,
    due_date        TEXT NOT NULL,
    done_at         TEXT,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_recalls_patient ON recalls(patient_id);
CREATE INDEX idx_recalls_due_date ON recalls(due_date);

-- +goose Down
DROP TABLE recalls;
DROP TABLE recall_types;
DROP TABLE documents;
DROP TABLE payments;
DROP TABLE treatment_items;
DROP TABLE treatment_plans;
DROP TABLE chart_entries;
DROP TABLE appointments;
DROP TABLE patients;
DROP TABLE app_settings;
