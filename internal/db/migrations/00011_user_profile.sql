-- +goose Up

-- Dados profissionais do usuário, usados para compor o cabeçalho do
-- receituário/atestado (especialidade, nome completo, título acadêmico,
-- CRO, endereço e contato do profissional).
ALTER TABLE users ADD COLUMN full_name TEXT;
ALTER TABLE users ADD COLUMN specialty TEXT;
ALTER TABLE users ADD COLUMN title TEXT;
ALTER TABLE users ADD COLUMN cro TEXT;
ALTER TABLE users ADD COLUMN address TEXT;
ALTER TABLE users ADD COLUMN phone TEXT;
ALTER TABLE users ADD COLUMN email TEXT;

-- +goose Down

ALTER TABLE users DROP COLUMN email;
ALTER TABLE users DROP COLUMN phone;
ALTER TABLE users DROP COLUMN address;
ALTER TABLE users DROP COLUMN cro;
ALTER TABLE users DROP COLUMN title;
ALTER TABLE users DROP COLUMN specialty;
ALTER TABLE users DROP COLUMN full_name;
