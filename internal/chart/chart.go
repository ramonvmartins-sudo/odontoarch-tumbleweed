package chart

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type ChartEntry struct {
	ID            string `json:"id"`
	PatientID     string `json:"patientId"`
	ToothNumber   int    `json:"toothNumber"`
	Surface       string `json:"surface"`                 // oclusal | mesial | distal | vestibular | lingual | "" (dente inteiro)
	Status        string `json:"status"`                  // higido | tratado | cariado | ausente | planejado
	BracketStatus string `json:"bracketStatus,omitempty"` // colado | quebrado | removido
	// StatusSilent marca que o campo Status desta entrada não é um fato
	// clínico pra aparecer no histórico (ex: face virando "higido" só porque
	// um bracket foi colado nela — bracket só cola em dente saudável, então
	// isso não é uma decisão do dentista, é consequência lógica). Ainda vale
	// pro estado atual do odontograma; só as telas de histórico devem
	// ignorar o Status quando esta flag é true. Não afeta BracketStatus na
	// mesma entrada, que continua aparecendo no histórico normalmente.
	StatusSilent  bool   `json:"statusSilent,omitempty"`
	AppointmentID string `json:"appointmentId,omitempty"`
	Note          string `json:"note"`
	// GroupID agrupa entradas criadas na mesma ação de "Salvar intervenções"
	// (ver CreateBatch) — entradas com o mesmo GroupID formam uma única
	// evolução no histórico. Vazio para entradas avulsas.
	GroupID       string `json:"groupId,omitempty"`
	CreatedBy     string `json:"createdBy,omitempty"`
	CreatedByName string `json:"createdByName,omitempty"`
	RecordedAt    string `json:"recordedAt"`
}

var (
	ErrNotFound      = errors.New("registro não encontrado")
	ErrInvalidTooth  = errors.New("número de dente inválido")
	ErrInvalidStatus = errors.New("status inválido")
)

var validStatuses = map[string]bool{
	"higido":    true,
	"tratado":   true,
	"cariado":   true,
	"ausente":   true,
	"planejado": true,
}

var validBracketStatuses = map[string]bool{
	"colado":   true,
	"quebrado": true,
	"removido": true,
}

var validSurfaces = map[string]bool{
	"":           true, // dente inteiro (usado por "ausente")
	"oclusal":    true,
	"mesial":     true,
	"distal":     true,
	"vestibular": true,
	"lingual":    true,
}

// isValidToothNumber confere a notação FDI: quadrante 1-4, posição 1-8.
func isValidToothNumber(n int) bool {
	quadrant := n / 10
	position := n % 10
	return quadrant >= 1 && quadrant <= 4 && position >= 1 && position <= 8
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// CurrentStatus retorna o registro mais recente de cada dente que já
// recebeu alguma marcação — usado para desenhar o odontograma no estado
// atual do paciente.
func (s *Service) CurrentStatus(patientID string) ([]ChartEntry, error) {
	rows, err := s.db.Query(
		`SELECT e.id, e.patient_id, e.tooth_number, e.surface, e.status, COALESCE(e.bracket_status, ''), e.status_silent,
		        COALESCE(e.appointment_id, ''), e.note, COALESCE(e.group_id, ''), COALESCE(e.created_by, ''), COALESCE(cu.username, ''), e.recorded_at
		 FROM (
		     SELECT *, ROW_NUMBER() OVER (
		         PARTITION BY tooth_number, surface ORDER BY recorded_at DESC, id DESC
		     ) AS rn
		     FROM chart_entries WHERE patient_id = ?
		 ) e
		 LEFT JOIN users cu ON cu.id = e.created_by
		 WHERE e.rn = 1`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("consultar status atual do odontograma: %w", err)
	}
	defer rows.Close()
	return scanEntries(rows)
}

// History retorna todos os registros do paciente, mais recentes primeiro.
func (s *Service) History(patientID string) ([]ChartEntry, error) {
	rows, err := s.db.Query(
		`SELECT e.id, e.patient_id, e.tooth_number, e.surface, e.status, COALESCE(e.bracket_status, ''), e.status_silent,
		        COALESCE(e.appointment_id, ''), e.note, COALESCE(e.group_id, ''), COALESCE(e.created_by, ''), COALESCE(cu.username, ''), e.recorded_at
		 FROM chart_entries e
		 LEFT JOIN users cu ON cu.id = e.created_by
		 WHERE e.patient_id = ? ORDER BY e.recorded_at DESC, e.id DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("consultar histórico do odontograma: %w", err)
	}
	defer rows.Close()
	return scanEntries(rows)
}

func (s *Service) Create(e ChartEntry) (ChartEntry, error) {
	if err := validateEntry(e); err != nil {
		return ChartEntry{}, err
	}

	e.ID = uuid.NewString()
	e.RecordedAt = time.Now().UTC().Format(time.RFC3339)

	if _, err := s.db.Exec(insertSQL, insertArgs(e)...); err != nil {
		return ChartEntry{}, fmt.Errorf("criar registro do odontograma: %w", err)
	}
	return e, nil
}

// CreateBatch insere várias entradas numa única transação, todas com o mesmo
// GroupID — usado pelo botão "Salvar intervenções" do odontograma, que
// acumula várias alterações localmente e só grava tudo de uma vez. Quando o
// mesmo lote inclui notas gerais e/ou mini-implantes (ver
// internal/generalnotes, internal/implants), o frontend gera um groupID
// único e o repassa às três chamadas, pra que tudo vire uma única evolução
// no histórico — por isso groupID é recebido, não gerado aqui, quando
// informado.
func (s *Service) CreateBatch(entries []ChartEntry, groupID string) ([]ChartEntry, error) {
	if len(entries) == 0 {
		return nil, errors.New("nenhuma intervenção para salvar")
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
	saved := make([]ChartEntry, 0, len(entries))
	for _, e := range entries {
		e.ID = uuid.NewString()
		e.GroupID = groupID
		e.RecordedAt = now
		if _, err := tx.Exec(insertSQL, insertArgs(e)...); err != nil {
			return nil, fmt.Errorf("criar registro do odontograma: %w", err)
		}
		saved = append(saved, e)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("confirmar transação: %w", err)
	}
	return saved, nil
}

func validateEntry(e ChartEntry) error {
	if !isValidToothNumber(e.ToothNumber) {
		return ErrInvalidTooth
	}
	if !validStatuses[e.Status] {
		return ErrInvalidStatus
	}
	if !validSurfaces[e.Surface] {
		return ErrInvalidStatus
	}
	if e.BracketStatus != "" && !validBracketStatuses[e.BracketStatus] {
		return ErrInvalidStatus
	}
	return nil
}

const insertSQL = `INSERT INTO chart_entries (id, patient_id, tooth_number, surface, status, bracket_status, status_silent, appointment_id, note, group_id, created_by, recorded_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func insertArgs(e ChartEntry) []interface{} {
	var appointmentID, bracketStatus, groupID, createdBy interface{}
	if e.AppointmentID != "" {
		appointmentID = e.AppointmentID
	}
	if e.BracketStatus != "" {
		bracketStatus = e.BracketStatus
	}
	if e.GroupID != "" {
		groupID = e.GroupID
	}
	if e.CreatedBy != "" {
		createdBy = e.CreatedBy
	}
	return []interface{}{e.ID, e.PatientID, e.ToothNumber, e.Surface, e.Status, bracketStatus, e.StatusSilent, appointmentID, e.Note, groupID, createdBy, e.RecordedAt}
}

func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM chart_entries WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir registro do odontograma: %w", err)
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

func scanEntries(rows rowsScanner) ([]ChartEntry, error) {
	entries := []ChartEntry{}
	for rows.Next() {
		var e ChartEntry
		if err := rows.Scan(&e.ID, &e.PatientID, &e.ToothNumber, &e.Surface, &e.Status, &e.BracketStatus, &e.StatusSilent,
			&e.AppointmentID, &e.Note, &e.GroupID, &e.CreatedBy, &e.CreatedByName, &e.RecordedAt); err != nil {
			return nil, fmt.Errorf("ler registro do odontograma: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
