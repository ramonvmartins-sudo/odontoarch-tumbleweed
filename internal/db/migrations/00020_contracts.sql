-- +goose Up

-- Modelos de contrato/termo de consentimento, cadastrados em Configurações
-- — texto livre com placeholders (ver internal/contracts) substituídos ao
-- gerar um contrato pra um paciente específico.
CREATE TABLE document_templates (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

-- Contrato/termo já gerado para um paciente específico — guarda um
-- snapshot do texto já personalizado (rendered_body), imutável mesmo que o
-- modelo original (document_templates) seja editado ou excluído depois.
CREATE TABLE contract_instances (
    id            TEXT PRIMARY KEY,
    patient_id    TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    template_id   TEXT REFERENCES document_templates(id) ON DELETE SET NULL,
    title         TEXT NOT NULL,
    rendered_body TEXT NOT NULL,
    created_by    TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_contract_instances_patient ON contract_instances(patient_id);

-- +goose Down

DROP TABLE contract_instances;
DROP TABLE document_templates;
