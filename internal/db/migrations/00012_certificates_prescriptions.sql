-- +goose Up

CREATE TABLE atestados (
    id          TEXT PRIMARY KEY,
    patient_id  TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    issued_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    date        TEXT NOT NULL, -- "YYYY-MM-DD"
    start_at    TEXT NOT NULL, -- "HH:MM"
    end_at      TEXT NOT NULL, -- "HH:MM"
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_atestados_patient ON atestados(patient_id);

CREATE TABLE receituarios (
    id          TEXT PRIMARY KEY,
    patient_id  TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    issued_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    kind        TEXT NOT NULL, -- 'antibiotico' | 'orientacao'
    model_key   TEXT,          -- qual dos modelos fixos, quando kind = 'antibiotico'
    content     TEXT NOT NULL, -- texto final impresso, já resolvido no momento da emissão
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_receituarios_patient ON receituarios(patient_id);

-- +goose Down

DROP INDEX idx_receituarios_patient;
DROP TABLE receituarios;
DROP INDEX idx_atestados_patient;
DROP TABLE atestados;
