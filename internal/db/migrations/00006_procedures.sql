-- +goose Up

CREATE TABLE procedures (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    default_cost  INTEGER NOT NULL DEFAULT 0, -- em centavos
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_procedures_name ON procedures(name);

-- +goose Down

DROP TABLE procedures;
