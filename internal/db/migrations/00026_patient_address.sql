-- +goose Up

-- Endereço do paciente — opcional, usado hoje só para preencher o tomador
-- na emissão de NFS-e (ver módulo fiscal), mas fica disponível no cadastro
-- em geral.
ALTER TABLE patients ADD COLUMN address_street TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN address_number TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN address_complement TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN address_district TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN address_city TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN address_state TEXT NOT NULL DEFAULT '';
ALTER TABLE patients ADD COLUMN address_zip TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE patients DROP COLUMN address_street;
ALTER TABLE patients DROP COLUMN address_number;
ALTER TABLE patients DROP COLUMN address_complement;
ALTER TABLE patients DROP COLUMN address_district;
ALTER TABLE patients DROP COLUMN address_city;
ALTER TABLE patients DROP COLUMN address_state;
ALTER TABLE patients DROP COLUMN address_zip;
