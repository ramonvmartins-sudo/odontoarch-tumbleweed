-- +goose Up

-- Bug: o caminho do evento no servidor CalDAV estava sendo reconstruído como
-- "{calendário}/{uid}.ics", mas isso só é garantido para eventos criados
-- pelo próprio app — servidores como o Nextcloud escolhem seu próprio nome
-- de arquivo para eventos criados na ponta deles (celular, web). Guardar o
-- caminho real devolvido pelo servidor evita apagar/atualizar o recurso
-- errado (ou falhar silenciosamente), que fazia um evento descartado
-- reaparecer como pendente na sincronização seguinte.
ALTER TABLE appointments ADD COLUMN caldav_object_path TEXT;
ALTER TABLE caldav_pending_events ADD COLUMN object_path TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE caldav_pending_events DROP COLUMN object_path;
ALTER TABLE appointments DROP COLUMN caldav_object_path;
