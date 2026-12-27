// Package implants registra mini-implantes ortodônticos em pontos
// anatômicos fixos que não correspondem a um dente (ex: região
// interradicular, palatina, retromolar) — mesmo padrão append-only do
// odontograma (internal/chart), mas indexado por PointID em vez de
// tooth_number/surface.
package implants

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Entry struct {
	ID        string `json:"id"`
	PatientID string `json:"patientId"`
	PointID   string `json:"pointId"`
	// Status vazio representa "sem marcação" (equivalente ao WHOLE_TOOTH do
	// odontograma) — usado só internamente para desfazer um "planejado"
	// quando o item de orçamento correspondente é excluído (ver
	// httpapi.revertPlannedMarking), já que mini-implante não tem um status
	// "neutro" próprio como o "higido" do dente. Nunca é escolhido
	// diretamente pelo profissional na UI.
	Status        string `json:"status"` // "" | planejado | colocado | removido
	Note          string `json:"note"`
	GroupID       string `json:"groupId,omitempty"`
	CreatedBy     string `json:"createdBy,omitempty"`
	CreatedByName string `json:"createdByName,omitempty"`
	RecordedAt    string `json:"recordedAt"`
}

var (
	ErrNotFound      = errors.New("registro não encontrado")
	ErrInvalidPoint  = errors.New("ponto de mini-implante inválido")
	ErrInvalidStatus = errors.New("status inválido")
)

// validPoints são os 7 pontos fixos de mini-implante suportados pelo
// odontograma (ver frontend/src/lib/implants.ts, que compartilha esta
// mesma lista) — interradiculares e retromolares são bilaterais, a região
// palatina mediana/paramediana é um único ponto.
var validPoints = map[string]bool{
	"mi_sup_interrad_d": true,
	"mi_sup_interrad_e": true,
	"mi_inf_interrad_d": true,
	"mi_inf_interrad_e": true,
	"mi_palatina":       true,
	"mi_retromolar_d":   true,
	"mi_retromolar_e":   true,
}

var validStatuses = map[string]bool{"": true, "planejado": true, "colocado": true, "removido": true}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// CurrentStatus retorna o registro mais recente de cada ponto que já
// recebeu alguma marcação para o paciente.
func (s *Service) CurrentStatus(patientID string) ([]Entry, error) {
	rows, err := s.db.Query(
		`SELECT e.id, e.patient_id, e.point_id, e.status, e.note, COALESCE(e.group_id, ''), COALESCE(e.created_by, ''), COALESCE(cu.username, ''), e.recorded_at
		 FROM (
		     SELECT *, ROW_NUMBER() OVER (
		         PARTITION BY point_id ORDER BY recorded_at DESC, id DESC
		     ) AS rn
		     FROM implant_point_entries WHERE patient_id = ?
		 ) e
		 LEFT JOIN users cu ON cu.id = e.created_by
		 WHERE e.rn = 1`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("consultar status atual dos mini-implantes: %w", err)
	}
	defer rows.Close()
	return scanEntries(rows)
}

func (s *Service) History(patientID string) ([]Entry, error) {
	rows, err := s.db.Query(
		`SELECT e.id, e.patient_id, e.point_id, e.status, e.note, COALESCE(e.group_id, ''), COALESCE(e.created_by, ''), COALESCE(cu.username, ''), e.recorded_at
		 FROM implant_point_entries e
		 LEFT JOIN users cu ON cu.id = e.created_by
		 WHERE e.patient_id = ? ORDER BY e.recorded_at DESC, e.id DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("consultar histórico dos mini-implantes: %w", err)
	}
	defer rows.Close()
	return scanEntries(rows)
}

func (s *Service) Create(e Entry) (Entry, error) {
	if err := validateEntry(e); err != nil {
		return Entry{}, err
	}
	e.ID = uuid.NewString()
	e.RecordedAt = time.Now().UTC().Format(time.RFC3339)

	if err := insertEntry(s.db, e); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// CreateBatch insere vários registros numa única transação, todos com o
// mesmo GroupID — usado junto de chart.CreateBatch pelo botão "Salvar
// intervenções", que gera um groupID compartilhado pras três chamadas de
// lote (odontograma, notas gerais, mini-implantes) pra virar uma única
// evolução no histórico.
func (s *Service) CreateBatch(entries []Entry, groupID string) ([]Entry, error) {
	if len(entries) == 0 {
		return nil, errors.New("nenhum registro para salvar")
	}
	for _, e := range entries {
		if err := validateEntry(e); err != nil {
			return nil, err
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
	saved := make([]Entry, 0, len(entries))
	for _, e := range entries {
		e.ID = uuid.NewString()
		e.GroupID = groupID
		e.RecordedAt = now
		if err := insertEntry(tx, e); err != nil {
			return nil, err
		}
		saved = append(saved, e)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("confirmar transação: %w", err)
	}
	return saved, nil
}

// Delete remove um único registro do histórico de mini-implante — mesma
// operação que já existe pro odontograma (chart.Service.Delete), necessária
// pra desfazer uma marcação (ex: "planejado" clicado por engano) quando não
// há nenhum item de orçamento vinculado a ela (ver revertPlannedMarking em
// httpapi, que só age quando existe um item de tratamento associado).
func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM implant_point_entries WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir registro de mini-implante: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func validateEntry(e Entry) error {
	if !validPoints[e.PointID] {
		return ErrInvalidPoint
	}
	if !validStatuses[e.Status] {
		return ErrInvalidStatus
	}
	return nil
}

type execer interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
}

func insertEntry(db execer, e Entry) error {
	var groupID, createdBy interface{}
	if e.GroupID != "" {
		groupID = e.GroupID
	}
	if e.CreatedBy != "" {
		createdBy = e.CreatedBy
	}
	_, err := db.Exec(
		`INSERT INTO implant_point_entries (id, patient_id, point_id, status, note, group_id, created_by, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.PatientID, e.PointID, e.Status, e.Note, groupID, createdBy, e.RecordedAt,
	)
	if err != nil {
		return fmt.Errorf("criar registro de mini-implante: %w", err)
	}
	return nil
}

type rowsScanner interface {
	Next() bool
	Scan(dest ...interface{}) error
	Err() error
}

func scanEntries(rows rowsScanner) ([]Entry, error) {
	entries := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.PatientID, &e.PointID, &e.Status, &e.Note, &e.GroupID, &e.CreatedBy, &e.CreatedByName, &e.RecordedAt); err != nil {
			return nil, fmt.Errorf("ler registro de mini-implante: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
