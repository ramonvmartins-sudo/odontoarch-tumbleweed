-- +goose Up
-- Documentos que vieram da página de upload remoto (clínica de radiologia).
-- Cada linha é um documento do servidor que já foi baixado para o
-- prontuário. A cópia do servidor só é apagada depois que o usuário
-- confirma (status passa de 'aguardando_confirmacao' para
-- 'apagado_no_servidor'). Ver internal/remotedocs.
CREATE TABLE remote_document_imports (
    remote_id     TEXT PRIMARY KEY,
    document_id   TEXT REFERENCES documents(id) ON DELETE SET NULL,
    patient_id    TEXT NOT NULL,
    original_name TEXT NOT NULL,
    sha256        TEXT NOT NULL,
    status        TEXT NOT NULL,
    imported_at   TEXT NOT NULL,
    resolved_at   TEXT
);

CREATE INDEX idx_remote_document_imports_status ON remote_document_imports(status);

-- +goose Down
DROP INDEX idx_remote_document_imports_status;
DROP TABLE remote_document_imports;
