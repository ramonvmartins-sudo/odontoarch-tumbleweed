package ortho

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type OrthoTreatment struct {
	ID              string       `json:"id"`
	PatientID       string       `json:"patientId"`
	ApplianceType   string       `json:"applianceType"`
	Arch            string       `json:"arch"`   // superior | inferior | ambos
	Status          string       `json:"status"` // ativo | concluido | interrompido
	StartDate       string       `json:"startDate"`
	ExpectedEndDate string       `json:"expectedEndDate,omitempty"`
	Notes           string       `json:"notes"`
	Visits          []OrthoVisit `json:"visits"`
	CreatedBy       string       `json:"createdBy,omitempty"`
	CreatedByName   string       `json:"createdByName,omitempty"`
	UpdatedBy       string       `json:"updatedBy,omitempty"`
	UpdatedByName   string       `json:"updatedByName,omitempty"`
	CreatedAt       string       `json:"createdAt"`
	UpdatedAt       string       `json:"updatedAt"`
}

type OrthoVisit struct {
	ID               string `json:"id"`
	OrthoTreatmentID string `json:"orthoTreatmentId"`
	AppointmentID    string `json:"appointmentId,omitempty"`
	RecallID         string `json:"recallId,omitempty"`
	VisitDate        string `json:"visitDate"`
	UpperWire        string `json:"upperWire"`
	LowerWire        string `json:"lowerWire"`
	ProcedureType    string `json:"procedureType"`
	Notes            string `json:"notes"`
	NextVisitWeeks   *int   `json:"nextVisitWeeks"`
	NextConduct      string `json:"nextConduct"` // conduta a realizar na próxima sessão
	CreatedBy        string `json:"createdBy,omitempty"`
	CreatedByName    string `json:"createdByName,omitempty"`
	CreatedAt        string `json:"createdAt"`
	UpdatedBy        string `json:"updatedBy,omitempty"`
	UpdatedByName    string `json:"updatedByName,omitempty"`
	UpdatedAt        string `json:"updatedAt,omitempty"`
}

var (
	ErrNotFound      = errors.New("registro não encontrado")
	ErrInvalidArch   = errors.New("arco inválido")
	ErrInvalidStatus = errors.New("status inválido")
)

var validArches = map[string]bool{
	"superior": true,
	"inferior": true,
	"ambos":    true,
}

var validTreatmentStatuses = map[string]bool{
	"ativo":        true,
	"concluido":    true,
	"interrompido": true,
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) validateTreatment(t *OrthoTreatment) error {
	if t.PatientID == "" {
		return errors.New("paciente é obrigatório")
	}
	if t.ApplianceType == "" {
		return errors.New("tipo de aparelho é obrigatório")
	}
	if t.StartDate == "" {
		return errors.New("data de início é obrigatória")
	}
	if t.Arch == "" {
		t.Arch = "ambos"
	}
	if !validArches[t.Arch] {
		return ErrInvalidArch
	}
	if t.Status == "" {
		t.Status = "ativo"
	}
	if !validTreatmentStatuses[t.Status] {
		return ErrInvalidStatus
	}
	return nil
}

const treatmentColumns = `t.id, t.patient_id, t.appliance_type, t.arch, t.status, t.start_date,
	COALESCE(t.expected_end_date, ''), COALESCE(t.notes, ''),
	COALESCE(t.created_by, ''), COALESCE(cu.username, ''), COALESCE(t.updated_by, ''), COALESCE(uu.username, ''),
	t.created_at, t.updated_at`

const treatmentJoins = ` LEFT JOIN users cu ON cu.id = t.created_by LEFT JOIN users uu ON uu.id = t.updated_by`

// ListTreatments retorna os tratamentos ortodônticos do paciente, mais
// recentes primeiro, cada um já com suas visitas carregadas (mesmo padrão
// de treatments.ListPlans/itemsByPatient).
func (s *Service) ListTreatments(patientID string) ([]OrthoTreatment, error) {
	rows, err := s.db.Query(
		`SELECT `+treatmentColumns+` FROM ortho_treatments t`+treatmentJoins+` WHERE t.patient_id = ? ORDER BY t.created_at DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar tratamentos ortodônticos: %w", err)
	}
	defer rows.Close()

	treatments := []OrthoTreatment{}
	for rows.Next() {
		var t OrthoTreatment
		if err := rows.Scan(&t.ID, &t.PatientID, &t.ApplianceType, &t.Arch, &t.Status, &t.StartDate,
			&t.ExpectedEndDate, &t.Notes, &t.CreatedBy, &t.CreatedByName, &t.UpdatedBy, &t.UpdatedByName,
			&t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler tratamento ortodôntico: %w", err)
		}
		t.Visits = []OrthoVisit{}
		treatments = append(treatments, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	visits, err := s.visitsByPatient(patientID)
	if err != nil {
		return nil, err
	}
	visitsByTreatment := map[string][]OrthoVisit{}
	for _, v := range visits {
		visitsByTreatment[v.OrthoTreatmentID] = append(visitsByTreatment[v.OrthoTreatmentID], v)
	}
	for i := range treatments {
		if vs, ok := visitsByTreatment[treatments[i].ID]; ok {
			treatments[i].Visits = vs
		}
	}
	return treatments, nil
}

func (s *Service) visitsByPatient(patientID string) ([]OrthoVisit, error) {
	rows, err := s.db.Query(
		`SELECT `+visitColumns+`
		 FROM ortho_visits v JOIN ortho_treatments t ON t.id = v.ortho_treatment_id`+visitJoins+`
		 WHERE t.patient_id = ? ORDER BY v.visit_date DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar visitas ortodônticas: %w", err)
	}
	defer rows.Close()
	return scanVisits(rows)
}

// GetTreatment busca um tratamento sem carregar suas visitas — usado pelo
// handler HTTP para resolver o patientId ao compor a criação de recall.
func (s *Service) GetTreatment(id string) (OrthoTreatment, error) {
	row := s.db.QueryRow(`SELECT `+treatmentColumns+` FROM ortho_treatments t`+treatmentJoins+` WHERE t.id = ?`, id)
	var t OrthoTreatment
	if err := row.Scan(&t.ID, &t.PatientID, &t.ApplianceType, &t.Arch, &t.Status, &t.StartDate,
		&t.ExpectedEndDate, &t.Notes, &t.CreatedBy, &t.CreatedByName, &t.UpdatedBy, &t.UpdatedByName,
		&t.CreatedAt, &t.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrthoTreatment{}, ErrNotFound
		}
		return OrthoTreatment{}, fmt.Errorf("buscar tratamento ortodôntico: %w", err)
	}
	return t, nil
}

func (s *Service) CreateTreatment(t OrthoTreatment) (OrthoTreatment, error) {
	if err := s.validateTreatment(&t); err != nil {
		return OrthoTreatment{}, err
	}
	t.ID = uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	t.CreatedAt, t.UpdatedAt = now, now
	t.UpdatedBy = t.CreatedBy

	var expectedEndDate, createdBy, updatedBy interface{}
	if t.ExpectedEndDate != "" {
		expectedEndDate = t.ExpectedEndDate
	}
	if t.CreatedBy != "" {
		createdBy = t.CreatedBy
	}
	if t.UpdatedBy != "" {
		updatedBy = t.UpdatedBy
	}

	_, err := s.db.Exec(
		`INSERT INTO ortho_treatments (id, patient_id, appliance_type, arch, status, start_date, expected_end_date, notes, created_by, updated_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.PatientID, t.ApplianceType, t.Arch, t.Status, t.StartDate, expectedEndDate, t.Notes, createdBy, updatedBy, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		if isForeignKeyErr(err) {
			return OrthoTreatment{}, errors.New("paciente não encontrado")
		}
		return OrthoTreatment{}, fmt.Errorf("criar tratamento ortodôntico: %w", err)
	}
	t.Visits = []OrthoVisit{}
	return t, nil
}

func (s *Service) UpdateTreatment(id string, t OrthoTreatment) (OrthoTreatment, error) {
	if err := s.validateTreatment(&t); err != nil {
		return OrthoTreatment{}, err
	}
	t.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	var expectedEndDate, updatedBy interface{}
	if t.ExpectedEndDate != "" {
		expectedEndDate = t.ExpectedEndDate
	}
	if t.UpdatedBy != "" {
		updatedBy = t.UpdatedBy
	}

	res, err := s.db.Exec(
		`UPDATE ortho_treatments SET appliance_type = ?, arch = ?, status = ?, start_date = ?,
		                              expected_end_date = ?, notes = ?, updated_by = ?, updated_at = ?
		 WHERE id = ?`,
		t.ApplianceType, t.Arch, t.Status, t.StartDate, expectedEndDate, t.Notes, updatedBy, t.UpdatedAt, id,
	)
	if err != nil {
		return OrthoTreatment{}, fmt.Errorf("atualizar tratamento ortodôntico: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return OrthoTreatment{}, ErrNotFound
	}
	return s.GetTreatment(id)
}

func (s *Service) DeleteTreatment(id string) error {
	res, err := s.db.Exec(`DELETE FROM ortho_treatments WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir tratamento ortodôntico: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const visitColumns = `v.id, v.ortho_treatment_id, COALESCE(v.appointment_id, ''), COALESCE(v.recall_id, ''),
	v.visit_date, COALESCE(v.upper_wire, ''), COALESCE(v.lower_wire, ''), COALESCE(v.procedure_type, ''),
	COALESCE(v.notes, ''), v.next_visit_weeks, COALESCE(v.next_conduct, ''),
	COALESCE(v.created_by, ''), COALESCE(cu.username, ''), v.created_at,
	COALESCE(v.updated_by, ''), COALESCE(uu.username, ''), COALESCE(v.updated_at, '')`

const visitJoins = ` LEFT JOIN users cu ON cu.id = v.created_by LEFT JOIN users uu ON uu.id = v.updated_by`

func (s *Service) CreateVisit(treatmentID string, v OrthoVisit) (OrthoVisit, error) {
	if v.VisitDate == "" {
		return OrthoVisit{}, errors.New("data da visita é obrigatória")
	}
	v.ID = uuid.NewString()
	v.OrthoTreatmentID = treatmentID
	v.CreatedAt = time.Now().UTC().Format(time.RFC3339)

	var appointmentID, recallID, nextVisitWeeks, createdBy interface{}
	if v.AppointmentID != "" {
		appointmentID = v.AppointmentID
	}
	if v.RecallID != "" {
		recallID = v.RecallID
	}
	if v.NextVisitWeeks != nil {
		nextVisitWeeks = *v.NextVisitWeeks
	}
	if v.CreatedBy != "" {
		createdBy = v.CreatedBy
	}

	_, err := s.db.Exec(
		`INSERT INTO ortho_visits (id, ortho_treatment_id, appointment_id, recall_id, visit_date, upper_wire, lower_wire, procedure_type, notes, next_visit_weeks, next_conduct, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, v.OrthoTreatmentID, appointmentID, recallID, v.VisitDate, v.UpperWire, v.LowerWire,
		v.ProcedureType, v.Notes, nextVisitWeeks, v.NextConduct, createdBy, v.CreatedAt,
	)
	if err != nil {
		if isForeignKeyErr(err) {
			return OrthoVisit{}, errors.New("tratamento ortodôntico não encontrado")
		}
		return OrthoVisit{}, fmt.Errorf("criar visita ortodôntica: %w", err)
	}
	return v, nil
}

// GetVisit busca uma visita pelo id — usado pelo handler HTTP da errata
// para saber o recall que a visita já tinha antes da correção.
func (s *Service) GetVisit(id string) (OrthoVisit, error) {
	rows, err := s.db.Query(`SELECT `+visitColumns+` FROM ortho_visits v`+visitJoins+` WHERE v.id = ?`, id)
	if err != nil {
		return OrthoVisit{}, fmt.Errorf("buscar visita ortodôntica: %w", err)
	}
	defer rows.Close()
	visits, err := scanVisits(rows)
	if err != nil {
		return OrthoVisit{}, err
	}
	if len(visits) == 0 {
		return OrthoVisit{}, ErrNotFound
	}
	return visits[0], nil
}

// UpdateVisit corrige uma visita já registrada (errata). Não mexe no
// tratamento, no agendamento nem no recall vinculados: o recall é
// reajustado pelo handler HTTP, que conhece o módulo de Recall.
func (s *Service) UpdateVisit(id string, v OrthoVisit) (OrthoVisit, error) {
	if v.VisitDate == "" {
		return OrthoVisit{}, errors.New("data da visita é obrigatória")
	}
	var nextVisitWeeks, updatedBy interface{}
	if v.NextVisitWeeks != nil {
		nextVisitWeeks = *v.NextVisitWeeks
	}
	if v.UpdatedBy != "" {
		updatedBy = v.UpdatedBy
	}
	updatedAt := time.Now().UTC().Format(time.RFC3339)

	res, err := s.db.Exec(
		`UPDATE ortho_visits SET visit_date = ?, upper_wire = ?, lower_wire = ?, procedure_type = ?, notes = ?,
		                        next_visit_weeks = ?, next_conduct = ?, updated_by = ?, updated_at = ?
		 WHERE id = ?`,
		v.VisitDate, v.UpperWire, v.LowerWire, v.ProcedureType, v.Notes,
		nextVisitWeeks, v.NextConduct, updatedBy, updatedAt, id,
	)
	if err != nil {
		return OrthoVisit{}, fmt.Errorf("corrigir visita ortodôntica: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return OrthoVisit{}, ErrNotFound
	}
	return s.GetVisit(id)
}

// SetVisitRecall grava o recall criado automaticamente para a próxima
// ativação, chamado pelo handler HTTP depois de CreateVisit. Com recallID
// vazio, desvincula o recall da visita.
func (s *Service) SetVisitRecall(visitID, recallID string) error {
	var recallArg interface{}
	if recallID != "" {
		recallArg = recallID
	}
	res, err := s.db.Exec(`UPDATE ortho_visits SET recall_id = ? WHERE id = ?`, recallArg, visitID)
	if err != nil {
		return fmt.Errorf("gravar recall da visita: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) DeleteVisit(id string) error {
	res, err := s.db.Exec(`DELETE FROM ortho_visits WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir visita ortodôntica: %w", err)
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

func scanVisits(rows rowsScanner) ([]OrthoVisit, error) {
	visits := []OrthoVisit{}
	for rows.Next() {
		var v OrthoVisit
		var nextVisitWeeks sql.NullInt64
		if err := rows.Scan(&v.ID, &v.OrthoTreatmentID, &v.AppointmentID, &v.RecallID, &v.VisitDate,
			&v.UpperWire, &v.LowerWire, &v.ProcedureType, &v.Notes, &nextVisitWeeks, &v.NextConduct,
			&v.CreatedBy, &v.CreatedByName, &v.CreatedAt,
			&v.UpdatedBy, &v.UpdatedByName, &v.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler visita ortodôntica: %w", err)
		}
		if nextVisitWeeks.Valid {
			weeks := int(nextVisitWeeks.Int64)
			v.NextVisitWeeks = &weeks
		}
		visits = append(visits, v)
	}
	return visits, rows.Err()
}

func isForeignKeyErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY")
}
