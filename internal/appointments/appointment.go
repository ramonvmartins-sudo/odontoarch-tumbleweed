package appointments

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Datas/horários são guardados como texto local "YYYY-MM-DDTHH:MM:SS", sem
// conversão de fuso — o app roda inteiro numa única máquina/rede local, no
// fuso do sistema (America/Sao_Paulo), então não há necessidade de UTC.

type Appointment struct {
	ID               string `json:"id"`
	PatientID        string `json:"patientId"`
	PatientName      string `json:"patientName,omitempty"`
	StartAt          string `json:"startAt"`
	EndAt            string `json:"endAt"`
	Status           string `json:"status"`
	ProcedureNote    string `json:"procedureNote"`
	ProfessionalID   string `json:"professionalId,omitempty"`
	ProfessionalName string `json:"professionalName,omitempty"`
	CreatedBy        string `json:"createdBy,omitempty"`
	CreatedByName    string `json:"createdByName,omitempty"`
	UpdatedBy        string `json:"updatedBy,omitempty"`
	UpdatedByName    string `json:"updatedByName,omitempty"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
	CalDAVUID        string `json:"-"`
	CalDAVETag       string `json:"-"`
	CalDAVSyncedAt   string `json:"-"`
	CalDAVObjectPath string `json:"-"` // caminho real do recurso no servidor CalDAV, devolvido por ele — nunca reconstruído
}

var (
	ErrNotFound        = errors.New("consulta não encontrada")
	ErrPatientRequired = errors.New("paciente é obrigatório")
	ErrInvalidRange    = errors.New("horário de término deve ser depois do início")
	ErrInvalidStatus   = errors.New("status inválido")
)

var validStatuses = map[string]bool{
	"agendada":   true,
	"confirmada": true,
	"faltou":     true,
	"concluida":  true,
	"cancelada":  true,
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) validate(a *Appointment) error {
	a.PatientID = strings.TrimSpace(a.PatientID)
	if a.PatientID == "" {
		return ErrPatientRequired
	}
	if a.StartAt == "" || a.EndAt == "" {
		return errors.New("início e término são obrigatórios")
	}
	if a.EndAt <= a.StartAt {
		return ErrInvalidRange
	}
	if a.Status == "" {
		a.Status = "agendada"
	}
	if !validStatuses[a.Status] {
		return ErrInvalidStatus
	}
	return nil
}

const selectColumns = `a.id, a.patient_id, p.name, a.start_at, a.end_at, a.status, a.procedure_note,
	COALESCE(a.professional_id, ''), COALESCE(pu.username, ''),
	COALESCE(a.created_by, ''), COALESCE(cu.username, ''), COALESCE(a.updated_by, ''), COALESCE(uu.username, ''),
	a.created_at, a.updated_at,
	COALESCE(a.caldav_uid, ''), COALESCE(a.caldav_etag, ''), COALESCE(a.caldav_synced_at, ''), COALESCE(a.caldav_object_path, '')`

const joinClause = ` LEFT JOIN users pu ON pu.id = a.professional_id
	LEFT JOIN users cu ON cu.id = a.created_by LEFT JOIN users uu ON uu.id = a.updated_by`

func scanAppointment(row interface{ Scan(...interface{}) error }) (Appointment, error) {
	var a Appointment
	err := row.Scan(&a.ID, &a.PatientID, &a.PatientName, &a.StartAt, &a.EndAt, &a.Status, &a.ProcedureNote,
		&a.ProfessionalID, &a.ProfessionalName, &a.CreatedBy, &a.CreatedByName, &a.UpdatedBy, &a.UpdatedByName,
		&a.CreatedAt, &a.UpdatedAt, &a.CalDAVUID, &a.CalDAVETag, &a.CalDAVSyncedAt, &a.CalDAVObjectPath)
	return a, err
}

// List retorna consultas cujo início cai no intervalo [from, to), ordenadas
// por horário — usado tanto para a visão de dia quanto semana/mês (o
// frontend calcula o intervalo correspondente).
func (s *Service) List(from, to string) ([]Appointment, error) {
	rows, err := s.db.Query(
		`SELECT `+selectColumns+`
		 FROM appointments a JOIN patients p ON p.id = a.patient_id`+joinClause+`
		 WHERE a.start_at >= ? AND a.start_at < ?
		 ORDER BY a.start_at`,
		from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("listar consultas: %w", err)
	}
	defer rows.Close()

	list := []Appointment{}
	for rows.Next() {
		a, err := scanAppointment(rows)
		if err != nil {
			return nil, fmt.Errorf("ler consulta: %w", err)
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Service) Get(id string) (Appointment, error) {
	row := s.db.QueryRow(
		`SELECT `+selectColumns+`
		 FROM appointments a JOIN patients p ON p.id = a.patient_id`+joinClause+`
		 WHERE a.id = ?`, id,
	)
	a, err := scanAppointment(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Appointment{}, ErrNotFound
		}
		return Appointment{}, fmt.Errorf("buscar consulta: %w", err)
	}
	return a, nil
}

// GetByCalDAVUID busca a consulta já vinculada a um evento CalDAV pelo seu
// UID — usado pelo calendarsync para casar eventos remotos com registros
// locais durante o pull.
func (s *Service) GetByCalDAVUID(uid string) (Appointment, error) {
	row := s.db.QueryRow(
		`SELECT `+selectColumns+`
		 FROM appointments a JOIN patients p ON p.id = a.patient_id`+joinClause+`
		 WHERE a.caldav_uid = ?`, uid,
	)
	a, err := scanAppointment(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Appointment{}, ErrNotFound
		}
		return Appointment{}, fmt.Errorf("buscar consulta por caldav_uid: %w", err)
	}
	return a, nil
}

// ListForCalDAVPush retorna as consultas do profissional que ainda não
// foram enviadas ao CalDAV ou que mudaram localmente desde o último envio
// (caldav_synced_at < updated_at) — a "fila de envio" usada pelo push do
// calendarsync. Consultas canceladas não são reenviadas.
func (s *Service) ListForCalDAVPush(professionalID string) ([]Appointment, error) {
	rows, err := s.db.Query(
		`SELECT `+selectColumns+`
		 FROM appointments a JOIN patients p ON p.id = a.patient_id`+joinClause+`
		 WHERE a.professional_id = ? AND a.status != 'cancelada'
		   AND (a.caldav_uid IS NULL OR a.caldav_synced_at IS NULL OR a.caldav_synced_at < a.updated_at)
		 ORDER BY a.start_at`,
		professionalID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar consultas pendentes de envio ao CalDAV: %w", err)
	}
	defer rows.Close()

	list := []Appointment{}
	for rows.Next() {
		a, err := scanAppointment(rows)
		if err != nil {
			return nil, fmt.Errorf("ler consulta: %w", err)
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// SetCalDAVSync grava o resultado de um envio ao CalDAV (uid/etag/caminho
// real do recurso/quando) sem tocar em updated_at — usar Update() aqui
// criaria um loop, já que updated_at é justamente o que ListForCalDAVPush
// compara para decidir se a consulta está "suja". objectPath é sempre o
// caminho devolvido pelo servidor (nunca reconstruído a partir do uid — ver
// migração 00008), usado depois para atualizar/excluir o recurso certo.
func (s *Service) SetCalDAVSync(id, uid, etag, objectPath, syncedAt string) error {
	_, err := s.db.Exec(
		`UPDATE appointments SET caldav_uid = ?, caldav_etag = ?, caldav_object_path = ?, caldav_synced_at = ? WHERE id = ?`,
		uid, etag, objectPath, syncedAt, id,
	)
	if err != nil {
		return fmt.Errorf("gravar sincronização do CalDAV: %w", err)
	}
	return nil
}

// ApplyCalDAVPull aplica uma mudança vinda do servidor CalDAV (evento
// editado no celular) a uma consulta já vinculada — atualiza os dados e o
// estado de sincronização atomicamente, então a consulta não fica marcada
// como "suja" logo em seguida. Sempre regrava objectPath/etag mesmo quando
// o conteúdo não mudou, para autocorrigir consultas sincronizadas antes da
// migração 00008 (que não guardava o caminho real do recurso).
func (s *Service) ApplyCalDAVPull(id, startAt, endAt, objectPath, etag, syncedAt string) error {
	_, err := s.db.Exec(
		`UPDATE appointments SET start_at = ?, end_at = ?, caldav_object_path = ?, caldav_etag = ?, caldav_synced_at = ?, updated_at = ?
		 WHERE id = ?`,
		startAt, endAt, objectPath, etag, syncedAt, syncedAt, id,
	)
	if err != nil {
		return fmt.Errorf("aplicar mudança recebida do CalDAV: %w", err)
	}
	return nil
}

// MarkCanceledExternally marca a consulta como cancelada e desvincula do
// CalDAV — usado quando o evento correspondente some do servidor (apagado
// no celular). Nunca apaga o registro local.
func (s *Service) MarkCanceledExternally(id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	note := `[Removido no calendário externo]`
	_, err := s.db.Exec(
		`UPDATE appointments
		 SET status = 'cancelada', caldav_uid = NULL, caldav_etag = NULL, caldav_object_path = NULL, caldav_synced_at = NULL, updated_at = ?,
		     procedure_note = CASE WHEN procedure_note LIKE '%'||?||'%' THEN procedure_note ELSE trim(procedure_note || ' ' || ?) END
		 WHERE id = ?`,
		now, note, note, id,
	)
	if err != nil {
		return fmt.Errorf("marcar consulta como cancelada externamente: %w", err)
	}
	return nil
}

// BackfillProfessionalFromCreatedBy atribui o profissional responsável de
// consultas antigas (criadas antes do CalDAV existir) como quem as
// cadastrou — heurística usada uma única vez, na primeira ativação do
// CalDAV (ver internal/calendarsync).
func (s *Service) BackfillProfessionalFromCreatedBy() error {
	_, err := s.db.Exec(
		`UPDATE appointments SET professional_id = created_by WHERE professional_id IS NULL AND created_by IS NOT NULL`,
	)
	if err != nil {
		return fmt.Errorf("atribuir profissional retroativamente: %w", err)
	}
	return nil
}

func (s *Service) Create(a Appointment) (Appointment, error) {
	if err := s.validate(&a); err != nil {
		return Appointment{}, err
	}
	a.ID = uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	a.CreatedAt, a.UpdatedAt = now, now
	// Sem seletor de profissional explícito (CalDAV desabilitado, ou só um
	// usuário), assume-se que quem cadastrou é o profissional responsável.
	if a.ProfessionalID == "" {
		a.ProfessionalID = a.CreatedBy
	}

	var createdBy, updatedBy, professionalID interface{}
	if a.CreatedBy != "" {
		createdBy = a.CreatedBy
	}
	if a.UpdatedBy != "" {
		updatedBy = a.UpdatedBy
	}
	if a.ProfessionalID != "" {
		professionalID = a.ProfessionalID
	}

	_, err := s.db.Exec(
		`INSERT INTO appointments (id, patient_id, start_at, end_at, status, procedure_note, professional_id, created_by, updated_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.PatientID, a.StartAt, a.EndAt, a.Status, a.ProcedureNote, professionalID, createdBy, updatedBy, a.CreatedAt, a.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY") {
			return Appointment{}, errors.New("paciente não encontrado")
		}
		return Appointment{}, fmt.Errorf("criar consulta: %w", err)
	}
	return s.Get(a.ID)
}

func (s *Service) Update(id string, a Appointment) (Appointment, error) {
	if err := s.validate(&a); err != nil {
		return Appointment{}, err
	}
	a.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	var updatedBy interface{}
	if a.UpdatedBy != "" {
		updatedBy = a.UpdatedBy
	}

	// professional_id só é sobrescrito quando explicitamente enviado — o
	// formulário de consulta omite esse campo por completo quando o
	// seletor de profissional não está visível (CalDAV desabilitado ou só
	// um usuário), e isso não pode apagar um valor já definido.
	res, err := s.db.Exec(
		`UPDATE appointments SET patient_id = ?, start_at = ?, end_at = ?, status = ?,
		                          procedure_note = ?, professional_id = COALESCE(NULLIF(?, ''), professional_id),
		                          updated_by = ?, updated_at = ?
		 WHERE id = ?`,
		a.PatientID, a.StartAt, a.EndAt, a.Status, a.ProcedureNote, a.ProfessionalID, updatedBy, a.UpdatedAt, id,
	)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY") {
			return Appointment{}, errors.New("paciente não encontrado")
		}
		return Appointment{}, fmt.Errorf("atualizar consulta: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Appointment{}, ErrNotFound
	}
	return s.Get(id)
}

func (s *Service) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM appointments WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("excluir consulta: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
