package recalls

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type RecallType struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	IntervalMonths int    `json:"intervalMonths"`
}

type Recall struct {
	ID             string `json:"id"`
	PatientID      string `json:"patientId"`
	PatientName    string `json:"patientName,omitempty"`
	RecallTypeID   string `json:"recallTypeId"`
	RecallTypeName string `json:"recallTypeName,omitempty"`
	DueDate        string `json:"dueDate"`
	DoneAt         string `json:"doneAt,omitempty"`
	CreatedBy      string `json:"createdBy,omitempty"`
	CreatedByName  string `json:"createdByName,omitempty"`
	CreatedAt      string `json:"createdAt"`
}

var ErrNotFound = errors.New("registro não encontrado")

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) ListTypes() ([]RecallType, error) {
	rows, err := s.db.Query(`SELECT id, name, interval_months FROM recall_types ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("listar tipos de recall: %w", err)
	}
	defer rows.Close()

	types := []RecallType{}
	for rows.Next() {
		var t RecallType
		if err := rows.Scan(&t.ID, &t.Name, &t.IntervalMonths); err != nil {
			return nil, fmt.Errorf("ler tipo de recall: %w", err)
		}
		types = append(types, t)
	}
	return types, rows.Err()
}

func (s *Service) CreateType(name string, intervalMonths int) (RecallType, error) {
	if name == "" {
		return RecallType{}, errors.New("nome é obrigatório")
	}
	if intervalMonths <= 0 {
		return RecallType{}, errors.New("intervalo deve ser maior que zero")
	}
	t := RecallType{ID: uuid.NewString(), Name: name, IntervalMonths: intervalMonths}
	_, err := s.db.Exec(
		`INSERT INTO recall_types (id, name, interval_months) VALUES (?, ?, ?)`,
		t.ID, t.Name, t.IntervalMonths,
	)
	if err != nil {
		return RecallType{}, fmt.Errorf("criar tipo de recall: %w", err)
	}
	return t, nil
}

func (s *Service) DeleteType(id string) error {
	res, err := s.db.Exec(`DELETE FROM recall_types WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir tipo de recall: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const selectColumns = `r.id, r.patient_id, p.name, r.recall_type_id, rt.name, r.due_date, COALESCE(r.done_at, ''),
	COALESCE(r.created_by, ''), COALESCE(cu.username, ''), r.created_at`

const joinUsersClause = ` LEFT JOIN users cu ON cu.id = r.created_by`

func (s *Service) ListByPatient(patientID string) ([]Recall, error) {
	rows, err := s.db.Query(
		`SELECT `+selectColumns+`
		 FROM recalls r
		 JOIN patients p ON p.id = r.patient_id
		 JOIN recall_types rt ON rt.id = r.recall_type_id`+joinUsersClause+`
		 WHERE r.patient_id = ? ORDER BY r.due_date DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar recalls do paciente: %w", err)
	}
	defer rows.Close()
	return scanRecalls(rows)
}

// ListDue retorna recalls não concluídos com vencimento até `days` dias a
// partir de hoje (incluindo os já vencidos) — usado na tela de Recall para
// mostrar "vencidos/próximos" e nos Relatórios.
func (s *Service) ListDue(days int) ([]Recall, error) {
	limit := time.Now().AddDate(0, 0, days).Format("2006-01-02")
	rows, err := s.db.Query(
		`SELECT `+selectColumns+`
		 FROM recalls r
		 JOIN patients p ON p.id = r.patient_id
		 JOIN recall_types rt ON rt.id = r.recall_type_id`+joinUsersClause+`
		 WHERE r.done_at IS NULL AND r.due_date <= ?
		 ORDER BY r.due_date`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("listar recalls pendentes: %w", err)
	}
	defer rows.Close()
	return scanRecalls(rows)
}

func (s *Service) Create(patientID, recallTypeID, dueDate, createdBy string) (Recall, error) {
	if dueDate == "" {
		return Recall{}, errors.New("data de retorno é obrigatória")
	}
	r := Recall{
		ID: uuid.NewString(), PatientID: patientID, RecallTypeID: recallTypeID, DueDate: dueDate, CreatedBy: createdBy,
	}
	r.CreatedAt = time.Now().UTC().Format(time.RFC3339)

	var createdByArg interface{}
	if r.CreatedBy != "" {
		createdByArg = r.CreatedBy
	}

	_, err := s.db.Exec(
		`INSERT INTO recalls (id, patient_id, recall_type_id, due_date, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		r.ID, r.PatientID, r.RecallTypeID, r.DueDate, createdByArg, r.CreatedAt,
	)
	if err != nil {
		return Recall{}, fmt.Errorf("criar recall: %w", err)
	}
	return r, nil
}

// MarkDone conclui o recall e, com base no intervalo do tipo, já agenda o
// próximo automaticamente — essa é a razão de existir do módulo.
func (s *Service) MarkDone(id, userID string) (Recall, error) {
	var patientID, recallTypeID string
	var intervalMonths int
	err := s.db.QueryRow(
		`SELECT r.patient_id, r.recall_type_id, rt.interval_months
		 FROM recalls r JOIN recall_types rt ON rt.id = r.recall_type_id
		 WHERE r.id = ?`, id,
	).Scan(&patientID, &recallTypeID, &intervalMonths)
	if errors.Is(err, sql.ErrNoRows) {
		return Recall{}, ErrNotFound
	}
	if err != nil {
		return Recall{}, fmt.Errorf("buscar recall: %w", err)
	}

	now := time.Now().UTC()
	doneAt := now.Format(time.RFC3339)
	if _, err := s.db.Exec(`UPDATE recalls SET done_at = ? WHERE id = ?`, doneAt, id); err != nil {
		return Recall{}, fmt.Errorf("concluir recall: %w", err)
	}

	nextDueDate := now.AddDate(0, intervalMonths, 0).Format("2006-01-02")
	return s.Create(patientID, recallTypeID, nextDueDate, userID)
}

// RescheduleIfPending muda a data de um recall que ainda não foi
// concluído e diz se mudou. Recall já concluído fica como está. Devolve
// ErrNotFound se o recall não existe mais.
func (s *Service) RescheduleIfPending(id, dueDate string) (bool, error) {
	var doneAt sql.NullString
	err := s.db.QueryRow(`SELECT done_at FROM recalls WHERE id = ?`, id).Scan(&doneAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("buscar recall: %w", err)
	}
	if doneAt.Valid && doneAt.String != "" {
		return false, nil
	}
	if _, err := s.db.Exec(`UPDATE recalls SET due_date = ? WHERE id = ?`, dueDate, id); err != nil {
		return false, fmt.Errorf("reagendar recall: %w", err)
	}
	return true, nil
}

// DeleteIfPending apaga o recall só se ele ainda não foi concluído e diz
// se apagou.
func (s *Service) DeleteIfPending(id string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM recalls WHERE id = ? AND (done_at IS NULL OR done_at = '')`, id)
	if err != nil {
		return false, fmt.Errorf("excluir recall: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM recalls WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir recall: %w", err)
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

func scanRecalls(rows rowsScanner) ([]Recall, error) {
	list := []Recall{}
	for rows.Next() {
		var r Recall
		if err := rows.Scan(&r.ID, &r.PatientID, &r.PatientName, &r.RecallTypeID, &r.RecallTypeName,
			&r.DueDate, &r.DoneAt, &r.CreatedBy, &r.CreatedByName, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler recall: %w", err)
		}
		list = append(list, r)
	}
	return list, rows.Err()
}
