-- +goose Up

CREATE TABLE patient_birthday_messages (
    id           TEXT PRIMARY KEY,
    patient_id   TEXT NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    sent_year    INTEGER NOT NULL,
    sent_at      TEXT NOT NULL
);

CREATE UNIQUE INDEX idx_patient_birthday_messages_patient_year ON patient_birthday_messages(patient_id, sent_year);

-- +goose Down

DROP INDEX idx_patient_birthday_messages_patient_year;
DROP TABLE patient_birthday_messages;
