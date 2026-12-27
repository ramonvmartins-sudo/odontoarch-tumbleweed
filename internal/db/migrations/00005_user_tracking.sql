-- +goose Up

ALTER TABLE patients ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE patients ADD COLUMN updated_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE appointments ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE appointments ADD COLUMN updated_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE chart_entries ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE treatment_plans ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE treatment_plans ADD COLUMN updated_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE treatment_items ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE treatment_items ADD COLUMN updated_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE payments ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE documents ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE recalls ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE ortho_treatments ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE ortho_treatments ADD COLUMN updated_by TEXT REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE ortho_visits ADD COLUMN created_by TEXT REFERENCES users(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE ortho_visits DROP COLUMN created_by;
ALTER TABLE ortho_treatments DROP COLUMN updated_by;
ALTER TABLE ortho_treatments DROP COLUMN created_by;
ALTER TABLE recalls DROP COLUMN created_by;
ALTER TABLE documents DROP COLUMN created_by;
ALTER TABLE payments DROP COLUMN created_by;
ALTER TABLE treatment_items DROP COLUMN updated_by;
ALTER TABLE treatment_items DROP COLUMN created_by;
ALTER TABLE treatment_plans DROP COLUMN updated_by;
ALTER TABLE treatment_plans DROP COLUMN created_by;
ALTER TABLE chart_entries DROP COLUMN created_by;
ALTER TABLE appointments DROP COLUMN updated_by;
ALTER TABLE appointments DROP COLUMN created_by;
ALTER TABLE patients DROP COLUMN updated_by;
ALTER TABLE patients DROP COLUMN created_by;
