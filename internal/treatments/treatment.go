package treatments

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Custos são guardados em centavos (inteiro) para evitar problemas de
// arredondamento com ponto flutuante.

type TreatmentPlan struct {
	ID              string          `json:"id"`
	PatientID       string          `json:"patientId"`
	Status          string          `json:"status"` // planejado | em_andamento | concluido
	Items           []TreatmentItem `json:"items"`
	CreatedBy       string          `json:"createdBy,omitempty"`
	CreatedByName   string          `json:"createdByName,omitempty"`
	UpdatedBy       string          `json:"updatedBy,omitempty"`
	UpdatedByName   string          `json:"updatedByName,omitempty"`
	CreatedAt       string          `json:"createdAt"`
	UpdatedAt       string          `json:"updatedAt"`
	RetroactiveDate string          `json:"retroactiveDate,omitempty"` // YYYY-MM-DD; presente só em orçamentos migrados da solução antiga
}

// RetroactiveItemUpdate descreve, para um orçamento retroativo (migrado de
// outro sistema), se o item já havia sido realizado e qual era o preço
// cobrado na época — ver Service.ApplyRetroactive.
type RetroactiveItemUpdate struct {
	ID   string `json:"id"`
	Done bool   `json:"done"`
	Cost int64  `json:"cost"`
}

type TreatmentItem struct {
	ID              string  `json:"id"`
	TreatmentPlanID string  `json:"treatmentPlanId"`
	ToothNumber     *int    `json:"toothNumber"`
	// Surface segue a mesma convenção de chart.ChartEntry.Surface (vazio =
	// dente inteiro) — guarda em qual face o item foi orçado, para que a
	// conclusão do item saiba exatamente o que marcar como "tratado" no
	// odontograma (ver httpapi.maybeMarkToothTratado). Só tem sentido quando
	// ToothNumber não é nil.
	Surface         string  `json:"surface"`
	// ImplantPointID, quando preenchido, indica que o item foi orçado a
	// partir de um ponto de mini-implante (não um dente) — ao concluir o
	// item, esse ponto é marcado automaticamente como "colocado" no
	// odontograma (ver httpapi.applyToothCompletionEffect). Mutuamente
	// exclusivo com ToothNumber na prática, embora nada force isso aqui.
	ImplantPointID  *string `json:"implantPointId"`
	Description     string  `json:"description"`
	EstimatedCost   int64   `json:"estimatedCost"` // centavos
	ProcedureID     *string `json:"procedureId"`   // procedimento do catálogo que originou o item, se houver
	Status          string  `json:"status"`        // planejado | em_andamento | concluido
	CreatedBy       string  `json:"createdBy,omitempty"`
	CreatedByName   string  `json:"createdByName,omitempty"`
	UpdatedBy       string  `json:"updatedBy,omitempty"`
	UpdatedByName   string  `json:"updatedByName,omitempty"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

var (
	ErrNotFound      = errors.New("registro não encontrado")
	ErrInvalidStatus = errors.New("status inválido")
	ErrInvalidDate   = errors.New("data inválida")
)

var validStatuses = map[string]bool{
	"planejado":    true,
	"em_andamento": true,
	"concluido":    true,
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// ListPlans retorna os planos de tratamento do paciente, mais recentes
// primeiro, cada um com seus itens já carregados.
func (s *Service) ListPlans(patientID string) ([]TreatmentPlan, error) {
	rows, err := s.db.Query(
		`SELECT tp.id, tp.patient_id, tp.status,
		        COALESCE(tp.created_by, ''), COALESCE(cu.username, ''), COALESCE(tp.updated_by, ''), COALESCE(uu.username, ''),
		        tp.created_at, tp.updated_at, COALESCE(tp.retroactive_date, '')
		 FROM treatment_plans tp
		 LEFT JOIN users cu ON cu.id = tp.created_by
		 LEFT JOIN users uu ON uu.id = tp.updated_by
		 WHERE tp.patient_id = ? ORDER BY tp.created_at DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar planos de tratamento: %w", err)
	}
	defer rows.Close()

	plans := []TreatmentPlan{}
	for rows.Next() {
		var p TreatmentPlan
		if err := rows.Scan(&p.ID, &p.PatientID, &p.Status,
			&p.CreatedBy, &p.CreatedByName, &p.UpdatedBy, &p.UpdatedByName, &p.CreatedAt, &p.UpdatedAt, &p.RetroactiveDate); err != nil {
			return nil, fmt.Errorf("ler plano de tratamento: %w", err)
		}
		p.Items = []TreatmentItem{}
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	items, err := s.itemsByPatient(patientID)
	if err != nil {
		return nil, err
	}
	itemsByPlan := map[string][]TreatmentItem{}
	for _, item := range items {
		itemsByPlan[item.TreatmentPlanID] = append(itemsByPlan[item.TreatmentPlanID], item)
	}
	for i := range plans {
		if its, ok := itemsByPlan[plans[i].ID]; ok {
			plans[i].Items = its
		}
	}
	return plans, nil
}

func (s *Service) itemsByPatient(patientID string) ([]TreatmentItem, error) {
	rows, err := s.db.Query(
		`SELECT ti.id, ti.treatment_plan_id, ti.tooth_number, ti.surface, ti.implant_point_id, ti.description, ti.estimated_cost,
		        ti.procedure_id, ti.status, COALESCE(ti.created_by, ''), COALESCE(cu.username, ''),
		        COALESCE(ti.updated_by, ''), COALESCE(uu.username, ''), ti.created_at, ti.updated_at
		 FROM treatment_items ti JOIN treatment_plans tp ON tp.id = ti.treatment_plan_id
		 LEFT JOIN users cu ON cu.id = ti.created_by
		 LEFT JOIN users uu ON uu.id = ti.updated_by
		 WHERE tp.patient_id = ? ORDER BY ti.created_at`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar itens de tratamento: %w", err)
	}
	defer rows.Close()
	return scanItems(rows)
}

// EnsureOpenPlan retorna o plano de tratamento mais recente do paciente que
// ainda não foi concluído, criando um novo se não houver nenhum. Usado pelo
// atalho de orçar procedimentos direto do odontograma, que não obriga o
// usuário a escolher um plano — ele só existe de verdade na aba Financeiro.
func (s *Service) EnsureOpenPlan(patientID, createdBy string) (TreatmentPlan, error) {
	plans, err := s.ListPlans(patientID)
	if err != nil {
		return TreatmentPlan{}, err
	}
	// ListPlans ordena por created_at desc, então o primeiro não concluído
	// encontrado já é o mais recente.
	for _, p := range plans {
		if p.Status != "concluido" {
			return p, nil
		}
	}
	return s.CreatePlan(patientID, createdBy)
}

func (s *Service) CreatePlan(patientID, createdBy string) (TreatmentPlan, error) {
	p := TreatmentPlan{ID: uuid.NewString(), PatientID: patientID, Status: "planejado", CreatedBy: createdBy, UpdatedBy: createdBy}
	now := time.Now().UTC().Format(time.RFC3339)
	p.CreatedAt, p.UpdatedAt = now, now

	var createdByArg, updatedByArg interface{}
	if p.CreatedBy != "" {
		createdByArg = p.CreatedBy
	}
	if p.UpdatedBy != "" {
		updatedByArg = p.UpdatedBy
	}

	_, err := s.db.Exec(
		`INSERT INTO treatment_plans (id, patient_id, status, created_by, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.PatientID, p.Status, createdByArg, updatedByArg, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return TreatmentPlan{}, fmt.Errorf("criar plano de tratamento: %w", err)
	}
	p.Items = []TreatmentItem{}
	return p, nil
}

func (s *Service) UpdatePlanStatus(id, status, updatedBy string) error {
	if !validStatuses[status] {
		return ErrInvalidStatus
	}
	var updatedByArg interface{}
	if updatedBy != "" {
		updatedByArg = updatedBy
	}
	res, err := s.db.Exec(
		`UPDATE treatment_plans SET status = ?, updated_by = ?, updated_at = ? WHERE id = ?`,
		status, updatedByArg, time.Now().UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return fmt.Errorf("atualizar plano de tratamento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) DeletePlan(id string) error {
	res, err := s.db.Exec(`DELETE FROM treatment_plans WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir plano de tratamento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetPlan busca um único plano de tratamento (com seus itens) pelo id —
// usado para devolver o plano atualizado depois de ApplyRetroactive.
func (s *Service) GetPlan(id string) (TreatmentPlan, error) {
	row := s.db.QueryRow(
		`SELECT tp.id, tp.patient_id, tp.status,
		        COALESCE(tp.created_by, ''), COALESCE(cu.username, ''), COALESCE(tp.updated_by, ''), COALESCE(uu.username, ''),
		        tp.created_at, tp.updated_at, COALESCE(tp.retroactive_date, '')
		 FROM treatment_plans tp
		 LEFT JOIN users cu ON cu.id = tp.created_by
		 LEFT JOIN users uu ON uu.id = tp.updated_by
		 WHERE tp.id = ?`,
		id,
	)
	var p TreatmentPlan
	if err := row.Scan(&p.ID, &p.PatientID, &p.Status,
		&p.CreatedBy, &p.CreatedByName, &p.UpdatedBy, &p.UpdatedByName, &p.CreatedAt, &p.UpdatedAt, &p.RetroactiveDate); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return TreatmentPlan{}, ErrNotFound
		}
		return TreatmentPlan{}, fmt.Errorf("buscar plano de tratamento: %w", err)
	}

	rows, err := s.db.Query(
		`SELECT ti.id, ti.treatment_plan_id, ti.tooth_number, ti.surface, ti.implant_point_id, ti.description, ti.estimated_cost,
		        ti.procedure_id, ti.status, COALESCE(ti.created_by, ''), COALESCE(cu.username, ''),
		        COALESCE(ti.updated_by, ''), COALESCE(uu.username, ''), ti.created_at, ti.updated_at
		 FROM treatment_items ti
		 LEFT JOIN users cu ON cu.id = ti.created_by
		 LEFT JOIN users uu ON uu.id = ti.updated_by
		 WHERE ti.treatment_plan_id = ? ORDER BY ti.created_at`,
		id,
	)
	if err != nil {
		return TreatmentPlan{}, fmt.Errorf("listar itens de tratamento: %w", err)
	}
	defer rows.Close()
	items, err := scanItems(rows)
	if err != nil {
		return TreatmentPlan{}, err
	}
	p.Items = items
	return p, nil
}

// ApplyRetroactive marca um plano de tratamento como um orçamento retroativo
// (migrado da solução antiga): grava a data em que o orçamento foi
// originalmente feito e, para os itens informados, o status ("já
// realizado" = concluido) e o preço cobrado na época. Usado uma única vez
// por orçamento migrado, antes de gerar o PDF (ver
// httpapi.handleTreatmentPlanApplyRetroactive).
func (s *Service) ApplyRetroactive(planID, date string, items []RetroactiveItemUpdate, updatedBy string) (TreatmentPlan, error) {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return TreatmentPlan{}, ErrInvalidDate
	}

	tx, err := s.db.Begin()
	if err != nil {
		return TreatmentPlan{}, fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	var updatedByArg interface{}
	if updatedBy != "" {
		updatedByArg = updatedBy
	}
	now := time.Now().UTC().Format(time.RFC3339)

	res, err := tx.Exec(
		`UPDATE treatment_plans SET retroactive_date = ?, updated_by = ?, updated_at = ? WHERE id = ?`,
		date, updatedByArg, now, planID,
	)
	if err != nil {
		return TreatmentPlan{}, fmt.Errorf("atualizar plano de tratamento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return TreatmentPlan{}, ErrNotFound
	}

	for _, item := range items {
		status := "planejado"
		if item.Done {
			status = "concluido"
		}
		if _, err := tx.Exec(
			`UPDATE treatment_items SET status = ?, estimated_cost = ?, updated_by = ?, updated_at = ? WHERE id = ? AND treatment_plan_id = ?`,
			status, item.Cost, updatedByArg, now, item.ID, planID,
		); err != nil {
			return TreatmentPlan{}, fmt.Errorf("atualizar item de tratamento: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return TreatmentPlan{}, fmt.Errorf("confirmar transação: %w", err)
	}

	return s.GetPlan(planID)
}

// GetItem busca um único item de tratamento pelo id — usado ao marcar um
// item como realizado, para saber o procedimento/estado atual antes de
// aplicar a mudança de status (ver httpapi.handleTreatmentItemComplete).
func (s *Service) GetItem(id string) (TreatmentItem, error) {
	row := s.db.QueryRow(
		`SELECT ti.id, ti.treatment_plan_id, ti.tooth_number, ti.surface, ti.implant_point_id, ti.description, ti.estimated_cost,
		        ti.procedure_id, ti.status, COALESCE(ti.created_by, ''), COALESCE(cu.username, ''),
		        COALESCE(ti.updated_by, ''), COALESCE(uu.username, ''), ti.created_at, ti.updated_at
		 FROM treatment_items ti
		 LEFT JOIN users cu ON cu.id = ti.created_by
		 LEFT JOIN users uu ON uu.id = ti.updated_by
		 WHERE ti.id = ?`,
		id,
	)
	var it TreatmentItem
	if err := row.Scan(&it.ID, &it.TreatmentPlanID, &it.ToothNumber, &it.Surface, &it.ImplantPointID, &it.Description,
		&it.EstimatedCost, &it.ProcedureID, &it.Status, &it.CreatedBy, &it.CreatedByName, &it.UpdatedBy, &it.UpdatedByName,
		&it.CreatedAt, &it.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return TreatmentItem{}, ErrNotFound
		}
		return TreatmentItem{}, fmt.Errorf("buscar item de tratamento: %w", err)
	}
	return it, nil
}

func (s *Service) CreateItem(planID string, item TreatmentItem) (TreatmentItem, error) {
	item.ID = uuid.NewString()
	item.TreatmentPlanID = planID
	if item.Status == "" {
		item.Status = "planejado"
	}
	if !validStatuses[item.Status] {
		return TreatmentItem{}, ErrInvalidStatus
	}
	now := time.Now().UTC().Format(time.RFC3339)
	item.CreatedAt, item.UpdatedAt = now, now
	item.UpdatedBy = item.CreatedBy

	var createdBy, updatedBy interface{}
	if item.CreatedBy != "" {
		createdBy = item.CreatedBy
	}
	if item.UpdatedBy != "" {
		updatedBy = item.UpdatedBy
	}

	_, err := s.db.Exec(
		`INSERT INTO treatment_items (id, treatment_plan_id, tooth_number, surface, implant_point_id, description, estimated_cost, procedure_id, status, created_by, updated_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.TreatmentPlanID, item.ToothNumber, item.Surface, item.ImplantPointID, item.Description, item.EstimatedCost,
		item.ProcedureID, item.Status, createdBy, updatedBy, item.CreatedAt, item.UpdatedAt,
	)
	if err != nil {
		return TreatmentItem{}, fmt.Errorf("criar item de tratamento: %w", err)
	}
	return item, nil
}

func (s *Service) UpdateItem(id string, item TreatmentItem) (TreatmentItem, error) {
	if item.Status == "" {
		item.Status = "planejado"
	}
	if !validStatuses[item.Status] {
		return TreatmentItem{}, ErrInvalidStatus
	}
	item.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	var updatedBy interface{}
	if item.UpdatedBy != "" {
		updatedBy = item.UpdatedBy
	}

	res, err := s.db.Exec(
		`UPDATE treatment_items SET tooth_number = ?, surface = ?, implant_point_id = ?, description = ?, estimated_cost = ?, procedure_id = ?, status = ?, updated_by = ?, updated_at = ?
		 WHERE id = ?`,
		item.ToothNumber, item.Surface, item.ImplantPointID, item.Description, item.EstimatedCost, item.ProcedureID, item.Status, updatedBy, item.UpdatedAt, id,
	)
	if err != nil {
		return TreatmentItem{}, fmt.Errorf("atualizar item de tratamento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return TreatmentItem{}, ErrNotFound
	}
	item.ID = id
	return item, nil
}

func (s *Service) DeleteItem(id string) error {
	res, err := s.db.Exec(`DELETE FROM treatment_items WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir item de tratamento: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type rowsScanner interface {
	Next() bool
	Scan(dest ...interface{}) error
	Err() error
}

func scanItems(rows rowsScanner) ([]TreatmentItem, error) {
	items := []TreatmentItem{}
	for rows.Next() {
		var it TreatmentItem
		if err := rows.Scan(&it.ID, &it.TreatmentPlanID, &it.ToothNumber, &it.Surface, &it.ImplantPointID, &it.Description,
			&it.EstimatedCost, &it.ProcedureID, &it.Status, &it.CreatedBy, &it.CreatedByName, &it.UpdatedBy, &it.UpdatedByName,
			&it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler item de tratamento: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
