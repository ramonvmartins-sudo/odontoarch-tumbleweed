-- +goose Up

ALTER TABLE appointments ADD COLUMN professional_id TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE appointments ADD COLUMN caldav_uid TEXT;
ALTER TABLE appointments ADD COLUMN caldav_etag TEXT;
ALTER TABLE appointments ADD COLUMN caldav_synced_at TEXT;

CREATE UNIQUE INDEX idx_appointments_caldav_uid ON appointments(caldav_uid) WHERE caldav_uid IS NOT NULL;

-- Mapeamento usuário -> calendário no servidor CalDAV (um calendário por
-- profissional, todos dentro de uma única conta CalDAV global da clínica).
CREATE TABLE caldav_calendars (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    calendar_url  TEXT NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE(user_id)
);

-- Eventos importados do CalDAV (ex: criados pelo celular) que ainda não
-- foram vinculados a um paciente cadastrado. Viram uma linha real em
-- appointments só quando o profissional faz esse vínculo manualmente.
CREATE TABLE caldav_pending_events (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    caldav_uid    TEXT NOT NULL,
    caldav_etag   TEXT,
    calendar_url  TEXT NOT NULL,
    summary       TEXT NOT NULL,
    start_at      TEXT NOT NULL,
    end_at        TEXT NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE(user_id, caldav_uid)
);

CREATE INDEX idx_caldav_pending_start_at ON caldav_pending_events(start_at);

-- +goose Down

DROP INDEX idx_caldav_pending_start_at;
DROP TABLE caldav_pending_events;
DROP TABLE caldav_calendars;
DROP INDEX idx_appointments_caldav_uid;
ALTER TABLE appointments DROP COLUMN caldav_synced_at;
ALTER TABLE appointments DROP COLUMN caldav_etag;
ALTER TABLE appointments DROP COLUMN caldav_uid;
ALTER TABLE appointments DROP COLUMN professional_id;
