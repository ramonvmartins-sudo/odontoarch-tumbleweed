-- +goose Up
-- Versão reservada. No odontoarch-fiscal, a 00027 criava as tabelas do
-- módulo fiscal (NFS-e), que não existe no odontoarch-tumbleweed. Bancos
-- vindos daquela versão já têm a 27 aplicada e guardam as tabelas
-- fiscal_config e fiscal_notes, que este app ignora (não são apagadas,
-- para não perder registro de notas já emitidas).
SELECT 1;

-- +goose Down
SELECT 1;
