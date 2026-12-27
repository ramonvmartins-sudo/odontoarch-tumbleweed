// Package generalnotes registra procedimentos que não são feitos num dente
// específico (ex: cirurgia de frênulo lingual) — o odontograma só cobre
// dentes, então essas anotações ficam num log à parte, exibido junto do
// histórico do odontograma no prontuário.
package generalnotes

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Note struct {
	ID            string `json:"id"`
	PatientID     string `json:"patientId"`
	Description   string `json:"description"`
	GroupID       string `json:"groupId,omitempty"`
	CreatedBy     string `json:"createdBy,omitempty"`
	CreatedByName string `json:"createdByName,omitempty"`
	RecordedAt    string `json:"recordedAt"`
}

var ErrNotFound = errors.New("nota não encontrada")

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(patientID string) ([]Note, error) {
	rows, err := s.db.Query(
		`SELECT n.id, n.patient_id, n.description, COALESCE(n.group_id, ''), COALESCE(n.created_by, ''), COALESCE(u.username, ''), n.recorded_at
		 FROM general_procedure_notes n
		 LEFT JOIN users u ON u.id = n.created_by
		 WHERE n.patient_id = ? ORDER BY n.recorded_at DESC, n.id DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar notas gerais: %w", err)
	}
	defer rows.Close()

	notes := []Note{}
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.PatientID, &n.Description, &n.GroupID, &n.CreatedBy, &n.CreatedByName, &n.RecordedAt); err != nil {
			return nil, fmt.Errorf("ler nota geral: %w", err)
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

func (s *Service) Create(n Note) (Note, error) {
	if n.Description == "" {
		return Note{}, errors.New("descrição é obrigatória")
	}
	n.ID = uuid.NewString()
	n.RecordedAt = time.Now().UTC().Format(time.RFC3339)

	if err := insertNote(s.db, n); err != nil {
		return Note{}, err
	}
	return n, nil
}

// CreateBatch insere várias notas numa única transação, todas com o mesmo
// GroupID — usado junto de chart.CreateBatch pelo botão "Salvar
// intervenções", que gera um groupID compartilhado pras três chamadas de
// lote (odontograma, notas gerais, mini-implantes) pra virar uma única
// evolução no histórico.
func (s *Service) CreateBatch(notes []Note, groupID string) ([]Note, error) {
	if len(notes) == 0 {
		return nil, errors.New("nenhuma nota para salvar")
	}
	for _, n := range notes {
		if n.Description == "" {
			return nil, errors.New("descrição é obrigatória")
		}
	}
	if groupID == "" {
		groupID = uuid.NewString()
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	saved := make([]Note, 0, len(notes))
	for _, n := range notes {
		n.ID = uuid.NewString()
		n.GroupID = groupID
		n.RecordedAt = now
		if err := insertNote(tx, n); err != nil {
			return nil, err
		}
		saved = append(saved, n)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("confirmar transação: %w", err)
	}
	return saved, nil
}

type execer interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
}

func insertNote(db execer, n Note) error {
	var groupID, createdBy interface{}
	if n.GroupID != "" {
		groupID = n.GroupID
	}
	if n.CreatedBy != "" {
		createdBy = n.CreatedBy
	}
	_, err := db.Exec(
		`INSERT INTO general_procedure_notes (id, patient_id, description, group_id, created_by, recorded_at) VALUES (?, ?, ?, ?, ?, ?)`,
		n.ID, n.PatientID, n.Description, groupID, createdBy, n.RecordedAt,
	)
	if err != nil {
		return fmt.Errorf("criar nota geral: %w", err)
	}
	return nil
}

func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM general_procedure_notes WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir nota geral: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
