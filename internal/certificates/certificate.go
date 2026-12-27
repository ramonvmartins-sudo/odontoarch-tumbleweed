// Package certificates gera e guarda o histórico de atestados emitidos
// para um paciente — comprovante de atendimento num dia/horário, usado
// quando o paciente precisa justificar sua ausência do trabalho/estudo.
package certificates

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("atestado não encontrado")

type Certificate struct {
	ID           string `json:"id"`
	PatientID    string `json:"patientId"`
	IssuedBy     string `json:"issuedBy,omitempty"`
	IssuedByName string `json:"issuedByName,omitempty"`
	Date         string `json:"date"`    // "YYYY-MM-DD"
	StartAt      string `json:"startAt"` // "HH:MM"
	EndAt        string `json:"endAt"`   // "HH:MM"
	CreatedAt    string `json:"createdAt"`
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Create grava um novo atestado emitido para o paciente.
func (s *Service) Create(patientID, date, startAt, endAt, issuedBy string) (Certificate, error) {
	if date == "" || startAt == "" || endAt == "" {
		return Certificate{}, errors.New("data e horários são obrigatórios")
	}

	c := Certificate{
		ID: uuid.NewString(), PatientID: patientID, IssuedBy: issuedBy,
		Date: date, StartAt: startAt, EndAt: endAt,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	var issuedByArg interface{}
	if c.IssuedBy != "" {
		issuedByArg = c.IssuedBy
	}
	_, err := s.db.Exec(
		`INSERT INTO atestados (id, patient_id, issued_by, date, start_at, end_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.PatientID, issuedByArg, c.Date, c.StartAt, c.EndAt, c.CreatedAt,
	)
	if err != nil {
		return Certificate{}, fmt.Errorf("criar atestado: %w", err)
	}
	return c, nil
}

// Get busca um atestado pelo id, com o nome de quem emitiu.
func (s *Service) Get(id string) (Certificate, error) {
	row := s.db.QueryRow(
		`SELECT a.id, a.patient_id, COALESCE(a.issued_by, ''), COALESCE(u.username, ''),
		        a.date, a.start_at, a.end_at, a.created_at
		 FROM atestados a
		 LEFT JOIN users u ON u.id = a.issued_by
		 WHERE a.id = ?`,
		id,
	)
	var c Certificate
	if err := row.Scan(&c.ID, &c.PatientID, &c.IssuedBy, &c.IssuedByName, &c.Date, &c.StartAt, &c.EndAt, &c.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Certificate{}, ErrNotFound
		}
		return Certificate{}, fmt.Errorf("buscar atestado: %w", err)
	}
	return c, nil
}

// ListByPatient retorna os atestados do paciente, mais recentes primeiro.
func (s *Service) ListByPatient(patientID string) ([]Certificate, error) {
	rows, err := s.db.Query(
		`SELECT a.id, a.patient_id, COALESCE(a.issued_by, ''), COALESCE(u.username, ''),
		        a.date, a.start_at, a.end_at, a.created_at
		 FROM atestados a
		 LEFT JOIN users u ON u.id = a.issued_by
		 WHERE a.patient_id = ? ORDER BY a.created_at DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar atestados: %w", err)
	}
	defer rows.Close()

	list := []Certificate{}
	for rows.Next() {
		var c Certificate
		if err := rows.Scan(&c.ID, &c.PatientID, &c.IssuedBy, &c.IssuedByName, &c.Date, &c.StartAt, &c.EndAt, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler atestado: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
