// Package inventory gerencia o estoque de produtos/materiais da clínica,
// compartilhado entre todos os usuários: catálogo de produtos, o vínculo de
// quanto cada procedimento do catálogo consome, o histórico de movimentações
// de estoque (consumo e entradas manuais) e a configuração do relatório
// semanal de consumo.
package inventory

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Product struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	UsageType       string `json:"usageType"` // unico | multiplo
	Unit            string `json:"unit"`
	CurrentQuantity int64  `json:"currentQuantity"`
	MinThreshold    int64  `json:"minThreshold"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// ProcedureProduct é o vínculo entre um procedimento do catálogo e um
// produto que ele consome, já com os dados do produto anexados (join) para
// facilitar o uso tanto na tela de cadastro do procedimento quanto na
// decisão de exibir ou não o diálogo "está próximo do fim?" ao concluir um
// item de tratamento.
type ProcedureProduct struct {
	ProcedureID string `json:"procedureId"`
	ProductID   string `json:"productId"`
	ProductName string `json:"productName"`
	UsageType   string `json:"usageType"`
	Unit        string `json:"unit"`
	// ToothNumber, quando preenchido, restringe este vínculo a um dente
	// específico (ex: "Bracket dente 14" só é deduzido quando o
	// procedimento é concluído no dente 14) — nil vale para qualquer dente.
	// Ver ConsumeForTreatmentItem: um vínculo específico do dente sempre
	// tem prioridade sobre um genérico do mesmo procedimento/produto.
	ToothNumber    *int  `json:"toothNumber"`
	QuantityPerUse int64 `json:"quantityPerUse"`
}

type ConsumptionRow struct {
	ProductID   string `json:"productId"`
	ProductName string `json:"productName"`
	Unit        string `json:"unit"`
	Quantity    int64  `json:"quantity"` // total consumido no período (positivo)
}

var (
	ErrNotFound              = errors.New("produto não encontrado")
	ErrTreatmentItemNotFound = errors.New("item de tratamento não encontrado")
	ErrInvalidUsageType      = errors.New("tipo de uso inválido")
)

var validUsageTypes = map[string]bool{"unico": true, "multiplo": true}

const (
	keyReportWeekday       = "inventory_report_weekday"
	keyReportLastGenerated = "inventory_report_last_generated"
)

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) ListProducts() ([]Product, error) {
	rows, err := s.db.Query(
		`SELECT id, name, usage_type, unit, current_quantity, min_threshold, created_at, updated_at
		 FROM products ORDER BY name`,
	)
	if err != nil {
		return nil, fmt.Errorf("listar produtos: %w", err)
	}
	defer rows.Close()
	return scanProducts(rows)
}

// ListCriticalProducts retorna os produtos cuja quantidade atual já atingiu
// ou passou do mínimo configurado — usado tanto pelo alerta exibido ao
// encerrar um atendimento quanto pela lista de compras em PDF.
func (s *Service) ListCriticalProducts() ([]Product, error) {
	rows, err := s.db.Query(
		`SELECT id, name, usage_type, unit, current_quantity, min_threshold, created_at, updated_at
		 FROM products WHERE current_quantity <= min_threshold ORDER BY name`,
	)
	if err != nil {
		return nil, fmt.Errorf("listar produtos críticos: %w", err)
	}
	defer rows.Close()
	return scanProducts(rows)
}

func (s *Service) validateProduct(p Product) error {
	if p.Name == "" {
		return errors.New("nome do produto é obrigatório")
	}
	if !validUsageTypes[p.UsageType] {
		return ErrInvalidUsageType
	}
	if p.MinThreshold < 0 || p.CurrentQuantity < 0 {
		return errors.New("quantidades não podem ser negativas")
	}
	return nil
}

func (s *Service) CreateProduct(p Product) (Product, error) {
	if p.Unit == "" {
		p.Unit = "unidade"
	}
	if err := s.validateProduct(p); err != nil {
		return Product{}, err
	}
	p.ID = uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	p.CreatedAt, p.UpdatedAt = now, now

	_, err := s.db.Exec(
		`INSERT INTO products (id, name, usage_type, unit, current_quantity, min_threshold, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.UsageType, p.Unit, p.CurrentQuantity, p.MinThreshold, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return Product{}, fmt.Errorf("criar produto: %w", err)
	}
	return p, nil
}

func (s *Service) UpdateProduct(id string, p Product) (Product, error) {
	if p.Unit == "" {
		p.Unit = "unidade"
	}
	if err := s.validateProduct(p); err != nil {
		return Product{}, err
	}
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	res, err := s.db.Exec(
		`UPDATE products SET name = ?, usage_type = ?, unit = ?, current_quantity = ?, min_threshold = ?, updated_at = ?
		 WHERE id = ?`,
		p.Name, p.UsageType, p.Unit, p.CurrentQuantity, p.MinThreshold, p.UpdatedAt, id,
	)
	if err != nil {
		return Product{}, fmt.Errorf("atualizar produto: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Product{}, ErrNotFound
	}
	p.ID = id
	return p, nil
}

func (s *Service) DeleteProduct(id string) error {
	res, err := s.db.Exec(`DELETE FROM products WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir produto: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AddStockEntry registra uma entrada manual de estoque (reposição/ajuste) e
// soma a quantidade atual do produto — sem isso o estoque só decresceria,
// nunca poderia ser reabastecido.
func (s *Service) AddStockEntry(productID string, quantity int64, createdBy string) error {
	if quantity == 0 {
		return errors.New("quantidade deve ser diferente de zero")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.Exec(
		`UPDATE products SET current_quantity = current_quantity + ?, updated_at = ? WHERE id = ?`,
		quantity, now, productID,
	)
	if err != nil {
		return fmt.Errorf("atualizar quantidade do produto: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	var createdByArg interface{}
	if createdBy != "" {
		createdByArg = createdBy
	}
	if _, err := tx.Exec(
		`INSERT INTO stock_movements (id, product_id, quantity_delta, reason, created_by, created_at)
		 VALUES (?, ?, ?, 'entrada_manual', ?, ?)`,
		uuid.NewString(), productID, quantity, createdByArg, now,
	); err != nil {
		return fmt.Errorf("registrar movimentação de estoque: %w", err)
	}
	return tx.Commit()
}

func (s *Service) ListProcedureProducts(procedureID string) ([]ProcedureProduct, error) {
	rows, err := s.db.Query(
		`SELECT pp.procedure_id, pp.product_id, p.name, p.usage_type, p.unit, pp.tooth_number, pp.quantity_per_use
		 FROM procedure_products pp JOIN products p ON p.id = pp.product_id
		 WHERE pp.procedure_id = ? ORDER BY p.name`,
		procedureID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar produtos do procedimento: %w", err)
	}
	defer rows.Close()
	return scanProcedureProducts(rows)
}

func scanProcedureProducts(rows rowsScanner) ([]ProcedureProduct, error) {
	links := []ProcedureProduct{}
	for rows.Next() {
		var l ProcedureProduct
		var tooth sql.NullInt64
		if err := rows.Scan(&l.ProcedureID, &l.ProductID, &l.ProductName, &l.UsageType, &l.Unit, &tooth, &l.QuantityPerUse); err != nil {
			return nil, fmt.Errorf("ler produto do procedimento: %w", err)
		}
		if tooth.Valid {
			n := int(tooth.Int64)
			l.ToothNumber = &n
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

// SetProcedureProducts substitui todo o conjunto de produtos vinculados a um
// procedimento pelo informado — mais simples do que reconciliar
// adições/remoções individuais para um formulário de "linha a linha".
func (s *Service) SetProcedureProducts(procedureID string, links []ProcedureProduct) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM procedure_products WHERE procedure_id = ?`, procedureID); err != nil {
		return fmt.Errorf("limpar produtos do procedimento: %w", err)
	}
	for _, l := range links {
		qty := l.QuantityPerUse
		if qty < 1 {
			qty = 1
		}
		var toothArg interface{}
		if l.ToothNumber != nil {
			toothArg = *l.ToothNumber
		}
		if _, err := tx.Exec(
			`INSERT INTO procedure_products (procedure_id, product_id, tooth_number, quantity_per_use) VALUES (?, ?, ?, ?)`,
			procedureID, l.ProductID, toothArg, qty,
		); err != nil {
			return fmt.Errorf("vincular produto ao procedimento: %w", err)
		}
	}
	return tx.Commit()
}

// ConsumeForTreatmentItem deduz do estoque os produtos vinculados ao
// procedimento que originou o item de tratamento: produtos de uso único
// sempre, produtos de múltiplos usos só quando o profissional confirmou (via
// nearEmptyProductIDs) que estão próximos do fim. Itens criados por
// descrição livre (sem procedimento do catálogo) não têm o que consumir e
// retornam sem erro.
func (s *Service) ConsumeForTreatmentItem(itemID string, nearEmptyProductIDs []string, createdBy string) error {
	var procedureID sql.NullString
	var itemTooth sql.NullInt64
	err := s.db.QueryRow(`SELECT procedure_id, tooth_number FROM treatment_items WHERE id = ?`, itemID).Scan(&procedureID, &itemTooth)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTreatmentItemNotFound
	}
	if err != nil {
		return fmt.Errorf("buscar item de tratamento: %w", err)
	}
	if !procedureID.Valid || procedureID.String == "" {
		return nil
	}

	allLinks, err := s.ListProcedureProducts(procedureID.String)
	if err != nil {
		return err
	}
	if len(allLinks) == 0 {
		return nil
	}
	var itemToothPtr *int
	if itemTooth.Valid {
		n := int(itemTooth.Int64)
		itemToothPtr = &n
	}
	links := selectLinksForTooth(allLinks, itemToothPtr)
	if len(links) == 0 {
		return nil
	}

	nearEmpty := make(map[string]bool, len(nearEmptyProductIDs))
	for _, id := range nearEmptyProductIDs {
		nearEmpty[id] = true
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	var createdByArg interface{}
	if createdBy != "" {
		createdByArg = createdBy
	}

	for _, link := range links {
		shouldDeduct := link.UsageType == "unico" || nearEmpty[link.ProductID]
		if !shouldDeduct {
			continue
		}
		if _, err := tx.Exec(
			`UPDATE products SET current_quantity = current_quantity - ?, updated_at = ? WHERE id = ?`,
			link.QuantityPerUse, now, link.ProductID,
		); err != nil {
			return fmt.Errorf("deduzir estoque: %w", err)
		}
		if _, err := tx.Exec(
			`INSERT INTO stock_movements (id, product_id, treatment_item_id, quantity_delta, reason, created_by, created_at)
			 VALUES (?, ?, ?, ?, 'consumo_procedimento', ?, ?)`,
			uuid.NewString(), link.ProductID, itemID, -link.QuantityPerUse, createdByArg, now,
		); err != nil {
			return fmt.Errorf("registrar consumo: %w", err)
		}
	}
	return tx.Commit()
}

// selectLinksForTooth escolhe, por produto, o vínculo mais específico
// aplicável ao dente do item: um vínculo com dente definido só se aplica se
// bater exatamente com itemTooth (senão é de outro dente, ignorado); entre
// um vínculo específico e um genérico (ToothNumber nil) pro mesmo produto,
// o específico tem prioridade — nunca deduz os dois pro mesmo produto.
func selectLinksForTooth(allLinks []ProcedureProduct, itemTooth *int) []ProcedureProduct {
	selected := make(map[string]ProcedureProduct, len(allLinks))
	order := make([]string, 0, len(allLinks))
	for _, link := range allLinks {
		if link.ToothNumber != nil {
			if itemTooth == nil || *link.ToothNumber != *itemTooth {
				continue
			}
		}
		existing, ok := selected[link.ProductID]
		if !ok {
			order = append(order, link.ProductID)
			selected[link.ProductID] = link
			continue
		}
		if existing.ToothNumber == nil && link.ToothNumber != nil {
			selected[link.ProductID] = link
		}
	}
	result := make([]ProcedureProduct, 0, len(order))
	for _, productID := range order {
		result = append(result, selected[productID])
	}
	return result
}

// ConsumptionSince soma o consumo por produto (reason = consumo_procedimento)
// no intervalo [from, to), para o relatório semanal em PDF.
func (s *Service) ConsumptionSince(from, to string) ([]ConsumptionRow, error) {
	rows, err := s.db.Query(
		`SELECT sm.product_id, p.name, p.unit, SUM(-sm.quantity_delta) AS qty
		 FROM stock_movements sm JOIN products p ON p.id = sm.product_id
		 WHERE sm.reason = 'consumo_procedimento' AND sm.created_at >= ? AND sm.created_at < ?
		 GROUP BY sm.product_id, p.name, p.unit
		 ORDER BY p.name`,
		from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("consultar consumo: %w", err)
	}
	defer rows.Close()

	result := []ConsumptionRow{}
	for rows.Next() {
		var c ConsumptionRow
		if err := rows.Scan(&c.ProductID, &c.ProductName, &c.Unit, &c.Quantity); err != nil {
			return nil, fmt.Errorf("ler consumo: %w", err)
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

// GetReportWeekday lê o dia da semana (0 = domingo .. 6 = sábado, igual
// time.Weekday) configurado para a geração automática do relatório semanal
// de consumo. Segunda-feira (1) é o padrão até o operador configurar outro.
func (s *Service) GetReportWeekday() (int, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, keyReportWeekday).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, nil
	}
	if err != nil {
		return 0, fmt.Errorf("consultar dia do relatório: %w", err)
	}
	var weekday int
	if _, err := fmt.Sscanf(value, "%d", &weekday); err != nil {
		return 1, nil
	}
	return weekday, nil
}

func (s *Service) SetReportWeekday(weekday int) error {
	if weekday < 0 || weekday > 6 {
		return errors.New("dia da semana inválido")
	}
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO app_settings (key, value) VALUES (?, ?)`,
		keyReportWeekday, fmt.Sprintf("%d", weekday),
	)
	if err != nil {
		return fmt.Errorf("gravar dia do relatório: %w", err)
	}
	return nil
}

// LastReportGeneratedDate e SetLastReportGeneratedDate guardam a data
// (YYYY-MM-DD) da última geração automática do relatório semanal, evitando
// que o job periódico gere o PDF mais de uma vez no mesmo dia.
func (s *Service) LastReportGeneratedDate() (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, keyReportLastGenerated).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("consultar última geração do relatório: %w", err)
	}
	return value, nil
}

func (s *Service) SetLastReportGeneratedDate(date string) error {
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO app_settings (key, value) VALUES (?, ?)`,
		keyReportLastGenerated, date,
	)
	if err != nil {
		return fmt.Errorf("gravar última geração do relatório: %w", err)
	}
	return nil
}

type rowsScanner interface {
	Next() bool
	Scan(dest ...interface{}) error
	Err() error
}

func scanProducts(rows rowsScanner) ([]Product, error) {
	products := []Product{}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.UsageType, &p.Unit, &p.CurrentQuantity, &p.MinThreshold, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler produto: %w", err)
		}
		products = append(products, p)
	}
	return products, rows.Err()
}
