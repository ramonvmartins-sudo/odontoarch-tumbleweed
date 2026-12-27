package calendarsync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odontoarch/internal/appointments"
)

// isNotFoundError reconhece uma resposta 404 do servidor CalDAV. A lib usada
// (go-webdav) só expõe esse detalhe via um tipo de erro do seu pacote
// internal, não importável daqui — checar a mensagem é o jeito disponível.
// Um 404 ao excluir é tratado como sucesso (idempotente): o recurso já não
// existe mais no servidor, que é justamente o estado desejado.
func isNotFoundError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "404 ")
}

// PendingEvent é um evento importado do CalDAV (ex: criado no celular) que
// ainda não foi vinculado a um paciente cadastrado — bloqueia o horário na
// Agenda até o profissional fazer esse vínculo manualmente.
type PendingEvent struct {
	ID      string `json:"id"`
	UserID  string `json:"userId"`
	Summary string `json:"summary"`
	StartAt string `json:"startAt"`
	EndAt   string `json:"endAt"`
}

var ErrPendingNotFound = errors.New("evento pendente não encontrado")

// ListPending retorna os eventos pendentes cujo início cai em [from, to) —
// mesmo formato de intervalo usado por appointments.Service.List, para o
// frontend mesclar os dois na grade da Agenda.
func (s *Service) ListPending(from, to string) ([]PendingEvent, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, summary, start_at, end_at FROM caldav_pending_events
		 WHERE start_at >= ? AND start_at < ? ORDER BY start_at`,
		from, to,
	)
	if err != nil {
		return nil, fmt.Errorf("listar eventos pendentes: %w", err)
	}
	defer rows.Close()

	list := []PendingEvent{}
	for rows.Next() {
		var p PendingEvent
		if err := rows.Scan(&p.ID, &p.UserID, &p.Summary, &p.StartAt, &p.EndAt); err != nil {
			return nil, fmt.Errorf("ler evento pendente: %w", err)
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

type pendingRef struct {
	event      PendingEvent
	uid        string
	etag       string
	objectPath string
}

func (s *Service) getPending(id string) (pendingRef, error) {
	var ref pendingRef
	err := s.db.QueryRow(
		`SELECT id, user_id, summary, start_at, end_at, caldav_uid, COALESCE(caldav_etag, ''), object_path
		 FROM caldav_pending_events WHERE id = ?`, id,
	).Scan(&ref.event.ID, &ref.event.UserID, &ref.event.Summary, &ref.event.StartAt, &ref.event.EndAt, &ref.uid, &ref.etag, &ref.objectPath)
	if err != nil {
		return pendingRef{}, ErrPendingNotFound
	}
	return ref, nil
}

// LinkPending vincula um evento pendente a um paciente cadastrado,
// transformando-o numa consulta real (mantém o mesmo caldav_uid/etag/
// caminho do recurso, para que a sincronização continue reconhecendo o
// mesmo evento e atualizando/excluindo o recurso certo depois).
func (s *Service) LinkPending(patientID, pendingID string) (appointments.Appointment, error) {
	ref, err := s.getPending(pendingID)
	if err != nil {
		return appointments.Appointment{}, err
	}

	appt, err := s.appointments.Create(appointments.Appointment{
		PatientID:      patientID,
		StartAt:        ref.event.StartAt,
		EndAt:          ref.event.EndAt,
		Status:         "agendada",
		ProfessionalID: ref.event.UserID,
		CreatedBy:      ref.event.UserID,
		UpdatedBy:      ref.event.UserID,
	})
	if err != nil {
		return appointments.Appointment{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.appointments.SetCalDAVSync(appt.ID, ref.uid, ref.etag, ref.objectPath, now); err != nil {
		return appointments.Appointment{}, err
	}

	if _, err := s.db.Exec(`DELETE FROM caldav_pending_events WHERE id = ?`, pendingID); err != nil {
		return appointments.Appointment{}, fmt.Errorf("remover evento pendente vinculado: %w", err)
	}

	return s.appointments.Get(appt.ID)
}

// DiscardPending descarta um evento pendente sem vincular a nenhum
// paciente. Também apaga o evento no servidor CalDAV, usando o caminho real
// do recurso (nunca reconstruído a partir do uid — servidores como o
// Nextcloud escolhem seu próprio nome de arquivo para eventos criados na
// ponta deles). Se a exclusão remota falhar, o pendente é mantido local —
// do contrário ele reapareceria "do nada" na sincronização seguinte, já que
// continuaria existindo no servidor mas sem mais nenhum rastro local dele.
func (s *Service) DiscardPending(ctx context.Context, pendingID string) error {
	ref, err := s.getPending(pendingID)
	if err != nil {
		return err
	}

	c, _, ok, err := s.client()
	if err != nil {
		return err
	}
	if ok && ref.objectPath != "" {
		if err := c.RemoveAll(ctx, ref.objectPath); err != nil && !isNotFoundError(err) {
			return fmt.Errorf("excluir evento no servidor CalDAV: %w", err)
		}
	}

	if _, err := s.db.Exec(`DELETE FROM caldav_pending_events WHERE id = ?`, pendingID); err != nil {
		return fmt.Errorf("remover evento pendente: %w", err)
	}
	return nil
}

// DeleteRemoteEvent apaga o recurso de uma consulta vinculada no servidor
// CalDAV — usado quando a consulta é excluída no app, para que o evento não
// reapareça como pendente na sincronização seguinte. objectPath vazio (nunca
// chegou a sincronizar) não faz nada.
func (s *Service) DeleteRemoteEvent(ctx context.Context, objectPath string) error {
	if objectPath == "" {
		return nil
	}
	c, _, ok, err := s.client()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if err := c.RemoveAll(ctx, objectPath); err != nil && !isNotFoundError(err) {
		return fmt.Errorf("excluir evento no servidor CalDAV: %w", err)
	}
	return nil
}

// EnableAndSync é chamado pelo httpapi na transição desabilitado->habilitado
// (ver settings.UpdateCalDAVSettings): garante os calendários de todo mundo,
// atribui retroativamente o profissional das consultas antigas (quem
// cadastrou = responsável) e já roda uma sincronização, para dar feedback de
// erro imediato na tela em vez de falhar silenciosamente no ticker.
func (s *Service) EnableAndSync(ctx context.Context) (Result, error) {
	if err := s.EnsureCalendars(ctx); err != nil {
		return Result{}, err
	}
	if err := s.appointments.BackfillProfessionalFromCreatedBy(); err != nil {
		return Result{}, err
	}
	return s.SyncAll(ctx)
}
