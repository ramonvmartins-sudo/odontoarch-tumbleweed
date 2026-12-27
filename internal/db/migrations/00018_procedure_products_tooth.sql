-- +goose Up

-- Permite vincular um produto de estoque a um dente específico (ex: um
-- bracket é diferente por dente — "Bracket dente 14" só é consumido quando
-- o procedimento é realizado no dente 14), além do vínculo genérico já
-- existente (tooth_number NULL = vale para qualquer dente). SQLite não
-- permite alterar a PRIMARY KEY de uma tabela existente, então recriamos.
CREATE TABLE procedure_products_new (
    procedure_id      TEXT NOT NULL REFERENCES procedures(id) ON DELETE CASCADE,
    product_id        TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    tooth_number       INTEGER,
    quantity_per_use  INTEGER NOT NULL DEFAULT 1
);

INSERT INTO procedure_products_new (procedure_id, product_id, tooth_number, quantity_per_use)
    SELECT procedure_id, product_id, NULL, quantity_per_use FROM procedure_products;

DROP TABLE procedure_products;
ALTER TABLE procedure_products_new RENAME TO procedure_products;

-- COALESCE(tooth_number, -1) trata "qualquer dente" (NULL) como um valor só
-- pra fins de unicidade, senão SQLite trataria cada NULL como distinto e
-- permitiria duplicatas do vínculo genérico.
CREATE UNIQUE INDEX ux_procedure_products ON procedure_products(procedure_id, product_id, COALESCE(tooth_number, -1));
CREATE INDEX idx_procedure_products_product ON procedure_products(product_id);

-- +goose Down

CREATE TABLE procedure_products_old (
    procedure_id      TEXT NOT NULL REFERENCES procedures(id) ON DELETE CASCADE,
    product_id        TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    quantity_per_use  INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (procedure_id, product_id)
);
INSERT INTO procedure_products_old (procedure_id, product_id, quantity_per_use)
    SELECT procedure_id, product_id, quantity_per_use FROM procedure_products GROUP BY procedure_id, product_id;
DROP TABLE procedure_products;
ALTER TABLE procedure_products_old RENAME TO procedure_products;
CREATE INDEX idx_procedure_products_product ON procedure_products(product_id);
