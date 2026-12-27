-- +goose Up

-- Uma conversa por número de telefone. patient_id fica nulo até o número ser
-- casado com um paciente cadastrado (automático por telefone normalizado, ou
-- manual pela tela de Mensagens quando não dá pra casar sozinho).
CREATE TABLE whatsapp_conversations (
    id               TEXT PRIMARY KEY,
    patient_id       TEXT REFERENCES patients(id) ON DELETE SET NULL,
    phone            TEXT NOT NULL UNIQUE,
    display_name     TEXT,
    unread_count     INTEGER NOT NULL DEFAULT 0,
    last_message_at  TEXT,
    created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_whatsapp_conversations_patient_id ON whatsapp_conversations(patient_id);
CREATE INDEX idx_whatsapp_conversations_last_message_at ON whatsapp_conversations(last_message_at);

CREATE TABLE whatsapp_messages (
    id                   TEXT PRIMARY KEY,
    conversation_id      TEXT NOT NULL REFERENCES whatsapp_conversations(id) ON DELETE CASCADE,
    direction            TEXT NOT NULL CHECK (direction IN ('in', 'out')),
    body                 TEXT,
    media_path           TEXT,
    media_mime           TEXT,
    media_original_name  TEXT,
    status               TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'delivered', 'read', 'failed')),
    wa_message_id        TEXT,
    sent_by              TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at           TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_whatsapp_messages_conversation_id ON whatsapp_messages(conversation_id, created_at);
CREATE INDEX idx_whatsapp_messages_wa_message_id ON whatsapp_messages(wa_message_id) WHERE wa_message_id IS NOT NULL;

-- Um registro por envio de lembrete efetivamente realizado (não por
-- consulta) — assim o mesmo mecanismo cobre tanto "lembrete único" quanto
-- "lembrete repetido a cada N dias" (internal/whatsapp calcula o próximo
-- envio elegível a partir do último registro aqui, ver Service.DueReminders).
CREATE TABLE appointment_reminders (
    id              TEXT PRIMARY KEY,
    appointment_id  TEXT NOT NULL REFERENCES appointments(id) ON DELETE CASCADE,
    sent_at         TEXT NOT NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_appointment_reminders_appointment_id ON appointment_reminders(appointment_id, sent_at);

-- +goose Down

DROP INDEX idx_appointment_reminders_appointment_id;
DROP TABLE appointment_reminders;
DROP INDEX idx_whatsapp_messages_wa_message_id;
DROP INDEX idx_whatsapp_messages_conversation_id;
DROP TABLE whatsapp_messages;
DROP INDEX idx_whatsapp_conversations_last_message_at;
DROP INDEX idx_whatsapp_conversations_patient_id;
DROP TABLE whatsapp_conversations;
