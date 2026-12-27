-- +goose Up

-- Catálogo de produtos/materiais do estoque da clínica, compartilhado entre
-- todos os usuários (mesmo banco, mesmo servidor). usage_type distingue
-- produtos de uso único (ex: bracket — deduzidos na hora, sem perguntar) de
-- produtos de múltiplos usos (ex: resina, fio — só deduzidos quando o
-- profissional confirma que estão próximos do fim).
CREATE TABLE products (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    usage_type        TEXT NOT NULL, -- 'unico' | 'multiplo'
    unit              TEXT NOT NULL DEFAULT 'unidade',
    current_quantity  INTEGER NOT NULL DEFAULT 0,
    min_threshold     INTEGER NOT NULL DEFAULT 0,
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_products_name ON products(name);

-- Quais produtos (e quanto de cada um) um procedimento do catálogo consome
-- por uso, para permitir a dedução automática quando um item de tratamento
-- baseado nele é marcado como realizado.
CREATE TABLE procedure_products (
    procedure_id      TEXT NOT NULL REFERENCES procedures(id) ON DELETE CASCADE,
    product_id        TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    quantity_per_use  INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (procedure_id, product_id)
);

CREATE INDEX idx_procedure_products_product ON procedure_products(product_id);

-- Histórico de movimentações de estoque: negativo = consumo (procedimento
-- concluído), positivo = entrada manual (reposição/ajuste). Alimenta tanto o
-- relatório semanal de consumo quanto a auditoria de quem mexeu no quê.
CREATE TABLE stock_movements (
    id                TEXT PRIMARY KEY,
    product_id        TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    treatment_item_id TEXT REFERENCES treatment_items(id) ON DELETE SET NULL,
    quantity_delta    INTEGER NOT NULL,
    reason            TEXT NOT NULL, -- 'consumo_procedimento' | 'entrada_manual' | 'ajuste_manual'
    created_by        TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX idx_stock_movements_product ON stock_movements(product_id);
CREATE INDEX idx_stock_movements_created_at ON stock_movements(created_at);

-- Liga um item de tratamento ao procedimento do catálogo que o originou,
-- necessário para saber quais produtos deduzir ao marcá-lo como realizado.
-- Fica nulo para itens criados com descrição livre (fora do catálogo).
ALTER TABLE treatment_items ADD COLUMN procedure_id TEXT REFERENCES procedures(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE treatment_items DROP COLUMN procedure_id;
DROP INDEX idx_stock_movements_created_at;
DROP INDEX idx_stock_movements_product;
DROP TABLE stock_movements;
DROP INDEX idx_procedure_products_product;
DROP TABLE procedure_products;
DROP INDEX idx_products_name;
DROP TABLE products;
