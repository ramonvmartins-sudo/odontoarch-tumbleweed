package calendarsync

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
	"github.com/google/uuid"

	"odontoarch/internal/appointments"
	"odontoarch/internal/auth"
)

const dateTimeLayout = "2006-01-02T15:04:05"

// SyncAll varre todo profissional com calendário mapeado: envia consultas
// locais novas/alteradas (push) e importa mudanças do servidor (pull). É
// seguro chamar em loop (ticker) — nunca retorna erro fatal, só loga e seue
// em frente por usuário, já que uma falha pontual (ex: servidor fora do ar)
// não deve travar o app nem impedir a sincronização dos demais.
func (s *Service) SyncAll(ctx context.Context) (Result, error) {
	c, _, ok, err := s.client()
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{}, nil
	}

	users, err := s.auth.ListUsers()
	if err != nil {
		return Result{}, err
	}

	var result Result
	for _, u := range users {
		calendarPath, err := s.calendarURLFor(u.ID)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			log.Printf("caldav: erro ao buscar calendário de %s: %v", u.Username, err)
			continue
		}

		pushed, err := s.pushUser(ctx, c, u, calendarPath)
		if err != nil {
			log.Printf("caldav: erro ao enviar consultas de %s: %v", u.Username, err)
		}
		result.Pushed += pushed

		imported, err := s.pullUser(ctx, c, u, calendarPath)
		if err != nil {
			log.Printf("caldav: erro ao importar eventos de %s: %v", u.Username, err)
		}
		result.Imported += imported
	}
	return result, nil
}

func (s *Service) calendarURLFor(userID string) (string, error) {
	var url string
	err := s.db.QueryRow(`SELECT calendar_url FROM caldav_calendars WHERE user_id = ?`, userID).Scan(&url)
	return url, err
}

func (s *Service) pushUser(ctx context.Context, c *caldav.Client, u auth.User, calendarPath string) (int, error) {
	pending, err := s.appointments.ListForCalDAVPush(u.ID)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, appt := range pending {
		uid := appt.CalDAVUID
		if uid == "" {
			uid = uuid.NewString()
		}
		cal, err := appointmentToICal(appt, uid)
		if err != nil {
			log.Printf("caldav: erro ao montar evento da consulta %s: %v", appt.ID, err)
			continue
		}

		// O caminho só é escolhido pelo app na primeira vez que ele cria o
		// evento (consulta nova, uid ainda vazio). Numa atualização
		// seguinte, usa o caminho real que o servidor devolveu — nunca
		// reconstruído — já que o servidor pode ter escolhido outro nome de
		// recurso (ex: evento vinculado a partir de um pendente do
		// Nextcloud).
		objPath := appt.CalDAVObjectPath
		if objPath == "" {
			objPath = calendarPath + uid + ".ics"
		}
		obj, err := c.PutCalendarObject(ctx, objPath, cal)
		if err != nil {
			log.Printf("caldav: erro ao enviar consulta %s: %v", appt.ID, err)
			continue
		}

		now := time.Now().UTC().Format(time.RFC3339)
		if err := s.appointments.SetCalDAVSync(appt.ID, uid, obj.ETag, objPath, now); err != nil {
			log.Printf("caldav: erro ao gravar sincronização da consulta %s: %v", appt.ID, err)
			continue
		}
		count++
	}
	return count, nil
}

func (s *Service) pullUser(ctx context.Context, c *caldav.Client, u auth.User, calendarPath string) (int, error) {
	// Janela de 180 dias à frente. Chegou a ser reduzida para 30 dias na
	// tentativa de mitigar travamentos observados em redes com problema de
	// MTU/fragmentação (resposta grande do REPORT nunca chegava), mas não
	// resolveu o problema — revertida para 180.
	from := time.Now().AddDate(0, 0, -7)
	to := time.Now().AddDate(0, 0, 180)
	fromStr := from.Format(dateTimeLayout)
	toStr := to.Format(dateTimeLayout)

	query := &caldav.CalendarQuery{
		CompRequest: caldav.CalendarCompRequest{Name: "VCALENDAR", AllProps: true, AllComps: true},
		CompFilter: caldav.CompFilter{
			Name:  "VCALENDAR",
			Comps: []caldav.CompFilter{{Name: "VEVENT", Start: from, End: to}},
		},
	}

	objs, err := c.QueryCalendar(ctx, calendarPath, query)
	if err != nil {
		return 0, fmt.Errorf("consultar calendário: %w", err)
	}

	log.Printf("[DEBUG CALDAV] pull %s: calendarPath=%s janela=%s..%s, servidor devolveu %d objeto(s)",
		u.Username, calendarPath, fromStr, toStr, len(objs))

	seenUIDs := map[string]bool{}
	imported := 0
	for _, obj := range objs {
		if obj.Data == nil {
			log.Printf("[DEBUG CALDAV] objeto %s: Data == nil (servidor não devolveu o calendar-data)", obj.Path)
			continue
		}
		events := obj.Data.Events()
		if len(events) == 0 {
			log.Printf("[DEBUG CALDAV] objeto %s: 0 VEVENT dentro do calendar-data", obj.Path)
			continue
		}
		ev := events[0]
		uid, err := ev.Props.Text(ical.PropUID)
		if err != nil || uid == "" {
			log.Printf("[DEBUG CALDAV] objeto %s: sem UID válido (err=%v)", obj.Path, err)
			continue
		}
		// O título do evento não vai pro log: costuma ter o nome do paciente
		// ("Consulta: Fulano"), e o log fica em disco para troubleshooting.
		log.Printf("[DEBUG CALDAV] objeto %s: uid=%s", obj.Path, uid)
		seenUIDs[uid] = true

		start, err1 := ev.DateTimeStart(time.Local)
		end, err2 := ev.DateTimeEnd(time.Local)
		if err1 != nil || err2 != nil {
			continue
		}
		startAt := start.In(time.Local).Format(dateTimeLayout)
		endAt := end.In(time.Local).Format(dateTimeLayout)
		summary, _ := ev.Props.Text(ical.PropSummary)

		existing, err := s.appointments.GetByCalDAVUID(uid)
		if err == nil {
			log.Printf("[DEBUG CALDAV] uid=%s já corresponde à consulta local %s (synced_at=%s updated_at=%s)",
				uid, existing.ID, existing.CalDAVSyncedAt, existing.UpdatedAt)
			// Regra de conflito: se a consulta tiver edição local ainda não
			// enviada, o próximo push sobrescreve o servidor de qualquer
			// forma — então só aplicamos a mudança remota quando não há
			// nada pendente localmente.
			if existing.CalDAVSyncedAt >= existing.UpdatedAt {
				// Sempre regrava (não só quando o etag muda) para
				// autocorrigir caldav_object_path em consultas
				// sincronizadas antes da migração 00008.
				if err := s.appointments.ApplyCalDAVPull(existing.ID, startAt, endAt, obj.Path, obj.ETag, time.Now().UTC().Format(time.RFC3339)); err != nil {
					log.Printf("caldav: erro ao aplicar mudança remota na consulta %s: %v", existing.ID, err)
					continue
				}
				if existing.CalDAVETag != obj.ETag {
					imported++
				}
			}
			continue
		}
		if err != appointments.ErrNotFound {
			log.Printf("caldav: erro ao buscar consulta por uid %s: %v", uid, err)
			continue
		}

		if err := s.upsertPending(u.ID, uid, obj.ETag, obj.Path, calendarPath, summary, startAt, endAt); err != nil {
			log.Printf("caldav: erro ao gravar evento pendente %s: %v", uid, err)
			continue
		}
		log.Printf("[DEBUG CALDAV] uid=%s novo — gravado como pendente (start=%s end=%s)", uid, startAt, endAt)
		imported++
	}

	if err := s.reconcileDeleted(u.ID, seenUIDs, fromStr, toStr); err != nil {
		log.Printf("caldav: erro ao reconciliar exclusões de %s: %v", u.Username, err)
	}

	return imported, nil
}

// reconcileDeleted marca como canceladas (nunca apaga) as consultas já
// vinculadas cujo evento sumiu do servidor, e remove pendentes órfãos —
// restrito à mesma janela de tempo consultada, já que nada fora dela foi de
// fato verificado.
func (s *Service) reconcileDeleted(userID string, seenUIDs map[string]bool, fromStr, toStr string) error {
	rows, err := s.db.Query(
		`SELECT id, caldav_uid FROM appointments
		 WHERE professional_id = ? AND caldav_uid IS NOT NULL AND status != 'cancelada'
		   AND start_at >= ? AND start_at < ?`,
		userID, fromStr, toStr,
	)
	if err != nil {
		return err
	}
	var toCancel []string
	for rows.Next() {
		var id, uid string
		if err := rows.Scan(&id, &uid); err != nil {
			rows.Close()
			return err
		}
		if !seenUIDs[uid] {
			toCancel = append(toCancel, id)
		}
	}
	rows.Close()
	for _, id := range toCancel {
		if err := s.appointments.MarkCanceledExternally(id); err != nil {
			return err
		}
	}

	rows, err = s.db.Query(
		`SELECT id, caldav_uid FROM caldav_pending_events WHERE user_id = ? AND start_at >= ? AND start_at < ?`,
		userID, fromStr, toStr,
	)
	if err != nil {
		return err
	}
	var toDelete []string
	for rows.Next() {
		var id, uid string
		if err := rows.Scan(&id, &uid); err != nil {
			rows.Close()
			return err
		}
		if !seenUIDs[uid] {
			toDelete = append(toDelete, id)
		}
	}
	rows.Close()
	for _, id := range toDelete {
		if _, err := s.db.Exec(`DELETE FROM caldav_pending_events WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// upsertPending grava/atualiza um evento pendente. object_path é sempre
// obj.Path — o caminho real devolvido pelo servidor — nunca reconstruído a
// partir do uid (ver migração 00008); a atualização sempre regrava esse
// campo, o que também autocorrige linhas gravadas antes da migração.
func (s *Service) upsertPending(userID, uid, etag, objectPath, calendarURL, summary, startAt, endAt string) error {
	_, err := s.db.Exec(
		`INSERT INTO caldav_pending_events (id, user_id, caldav_uid, caldav_etag, object_path, calendar_url, summary, start_at, end_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, caldav_uid) DO UPDATE SET
		   caldav_etag = excluded.caldav_etag, object_path = excluded.object_path, summary = excluded.summary,
		   start_at = excluded.start_at, end_at = excluded.end_at`,
		uuid.NewString(), userID, uid, etag, objectPath, calendarURL, summary, startAt, endAt, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func appointmentToICal(appt appointments.Appointment, uid string) (*ical.Calendar, error) {
	start, err := time.ParseInLocation(dateTimeLayout, appt.StartAt, time.Local)
	if err != nil {
		return nil, fmt.Errorf("horário de início inválido: %w", err)
	}
	end, err := time.ParseInLocation(dateTimeLayout, appt.EndAt, time.Local)
	if err != nil {
		return nil, fmt.Errorf("horário de término inválido: %w", err)
	}

	event := ical.NewEvent()
	event.Props.SetText(ical.PropUID, uid)
	event.Props.SetDateTime(ical.PropDateTimeStamp, time.Now().UTC())
	event.Props.SetDateTime(ical.PropDateTimeStart, start.UTC())
	event.Props.SetDateTime(ical.PropDateTimeEnd, end.UTC())
	event.Props.SetText(ical.PropSummary, "Consulta: "+appt.PatientName)
	if appt.ProcedureNote != "" {
		event.Props.SetText(ical.PropDescription, appt.ProcedureNote)
	}

	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropProductID, "-//OdontoArch//PT-BR")
	cal.Children = append(cal.Children, event.Component)
	return cal, nil
}
