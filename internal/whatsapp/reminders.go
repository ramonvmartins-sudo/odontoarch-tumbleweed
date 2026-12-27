package whatsapp

import (
	"database/sql"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"odontoarch/internal/appointments"
)

const appointmentTimeLayout = "2006-01-02T15:04:05"

// SendDueReminders é chamado pelo ticker de main.go — a cada execução (e uma
// vez imediatamente no startup, ver main.go) — e decide, para cada consulta
// futura elegível, se é hora de mandar (ou remandar) o lembrete configurado
// em Configurações. A decisão é sempre por comparação de relógio (nunca "o
// ticker disparou no minuto exato"), o que resolve sozinho o catch-up pedido:
// se o app ficou fechado na hora programada, a condição já está satisfeita
// assim que ele reabre.
//
// Erros em uma consulta específica (ex: paciente sem telefone) são só
// logados — não podem impedir o envio das demais.
func (s *Service) SendDueReminders() (sent int, err error) {
	settings, err := s.settings.GetReminderSettings()
	if err != nil {
		return 0, err
	}
	if !settings.Enabled {
		return 0, nil
	}
	if !s.sc.available {
		return 0, nil
	}
	status, err := s.Status()
	if err != nil || status.Status != "connected" {
		return 0, nil
	}

	now := time.Now()
	from := now.Format("2006-01-02T00:00:00")
	to := now.AddDate(0, 0, settings.DaysBefore+1).Format("2006-01-02T00:00:00")

	upcoming, err := s.appointments.List(from, to)
	if err != nil {
		return 0, err
	}

	for _, appt := range upcoming {
		if appt.Status != "agendada" && appt.Status != "confirmada" {
			continue
		}
		startAt, err := time.ParseInLocation(appointmentTimeLayout, appt.StartAt, time.Local)
		if err != nil {
			log.Printf("whatsapp: consulta %s com data inválida (%s): %v", appt.ID, appt.StartAt, err)
			continue
		}
		if !startAt.After(now) {
			continue // consulta já aconteceu (ou está acontecendo agora)
		}

		firstEligible := combineDateWithTime(startAt.AddDate(0, 0, -settings.DaysBefore), settings.SendTime)
		if now.Before(firstEligible) {
			continue // ainda não chegou a janela de envio
		}

		lastSent, err := s.lastReminderSentAt(appt.ID)
		if err != nil {
			log.Printf("whatsapp: erro ao consultar lembretes já enviados para %s: %v", appt.ID, err)
			continue
		}

		shouldSend := false
		switch {
		case lastSent.IsZero():
			shouldSend = true
		case settings.RepeatMode == "repeat":
			nextEligible := lastSent.AddDate(0, 0, settings.RepeatFrequencyDays)
			shouldSend = !now.Before(nextEligible)
		default: // "once" e já enviado
			shouldSend = false
		}
		if !shouldSend {
			continue
		}

		if err := s.sendReminderFor(appt, settings.MessageTemplate); err != nil {
			log.Printf("whatsapp: falha ao enviar lembrete da consulta %s: %v", appt.ID, err)
			continue
		}
		sent++
	}

	return sent, nil
}

func (s *Service) lastReminderSentAt(appointmentID string) (time.Time, error) {
	var sentAt string
	err := s.db.QueryRow(
		`SELECT sent_at FROM appointment_reminders WHERE appointment_id = ? ORDER BY sent_at DESC LIMIT 1`,
		appointmentID,
	).Scan(&sentAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, sentAt)
}

func (s *Service) sendReminderFor(appt appointments.Appointment, template string) error {
	conv, err := s.EnsureConversationForPatient(appt.PatientID)
	if err != nil {
		return err
	}

	startAt, _ := time.ParseInLocation(appointmentTimeLayout, appt.StartAt, time.Local)
	text := renderReminderTemplate(template, appt.PatientName, startAt, appt.ProfessionalName)

	if _, err := s.SendText(conv.ID, text, ""); err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(
		`INSERT INTO appointment_reminders (id, appointment_id, sent_at) VALUES (?, ?, ?)`,
		uuid.NewString(), appt.ID, now,
	); err != nil {
		return err
	}
	return nil
}

func renderReminderTemplate(template, patientName string, startAt time.Time, professionalName string) string {
	replacer := strings.NewReplacer(
		"{{paciente}}", patientName,
		"{{data}}", startAt.Format("02/01/2006"),
		"{{hora}}", startAt.Format("15:04"),
		"{{profissional}}", professionalName,
	)
	return replacer.Replace(template)
}

func combineDateWithTime(date time.Time, hhmm string) time.Time {
	hour, minute := 9, 0
	parts := strings.SplitN(hhmm, ":", 2)
	if len(parts) == 2 {
		if h, err := strconv.Atoi(parts[0]); err == nil {
			hour = h
		}
		if m, err := strconv.Atoi(parts[1]); err == nil {
			minute = m
		}
	}
	return time.Date(date.Year(), date.Month(), date.Day(), hour, minute, 0, 0, date.Location())
}
