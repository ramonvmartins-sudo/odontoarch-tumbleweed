package whatsapp

import (
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// birthdayCatchUpToleranceDays é o número máximo de dias, após o
// aniversário, em que ainda vale a pena mandar a mensagem atrasada. Passado
// isso, o aniversário daquele ano é considerado perdido.
const birthdayCatchUpToleranceDays = 7

// SendDueBirthdayMessages é chamado pelo ticker de main.go (e uma vez
// imediatamente no startup) e decide, para cada paciente aniversariante nos
// últimos birthdayCatchUpToleranceDays dias (incluindo hoje), se é hora de
// mandar a mensagem de parabéns. Hoje usa a mensagem normal (respeitando o
// horário configurado); dias anteriores usam a mensagem de atraso e saem
// imediatamente, sem esperar o horário — se o app ficou fechado no dia
// certo, o aniversariante recebe a mensagem assim que o app reabrir.
//
// Erros em um paciente específico (ex: sem telefone) são só logados — não
// podem impedir o envio dos demais.
func (s *Service) SendDueBirthdayMessages() (sent int, err error) {
	settings, err := s.settings.GetBirthdaySettings()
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

	for daysAgo := 0; daysAgo <= birthdayCatchUpToleranceDays; daysAgo++ {
		occurrence := now.AddDate(0, 0, -daysAgo)
		isToday := daysAgo == 0

		if isToday {
			sendAt := combineDateWithTime(now, settings.SendTime)
			if now.Before(sendAt) {
				continue // ainda não chegou o horário de hoje
			}
		}

		candidates, err := s.patients.ListBornOnDate(occurrence.Format("01-02"))
		if err != nil {
			return sent, err
		}

		template := settings.MessageTemplate
		if !isToday {
			template = settings.LateMessageTemplate
		}

		for _, p := range candidates {
			alreadySent, err := s.birthdayMessageSentForYear(p.ID, occurrence.Year())
			if err != nil {
				log.Printf("whatsapp: erro ao consultar mensagens de aniversário já enviadas para %s: %v", p.ID, err)
				continue
			}
			if alreadySent {
				continue
			}
			if err := s.sendBirthdayMessageFor(p.ID, p.Name, p.BirthDate, template, occurrence.Year()); err != nil {
				log.Printf("whatsapp: falha ao enviar mensagem de aniversário para %s: %v", p.ID, err)
				continue
			}
			sent++
		}
	}

	return sent, nil
}

func (s *Service) birthdayMessageSentForYear(patientID string, year int) (bool, error) {
	var count int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM patient_birthday_messages WHERE patient_id = ? AND sent_year = ?`,
		patientID, year,
	).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Service) sendBirthdayMessageFor(patientID, patientName, birthDate, template string, occurrenceYear int) error {
	conv, err := s.EnsureConversationForPatient(patientID)
	if err != nil {
		return err
	}

	text := renderBirthdayTemplate(template, patientName, birthDate, occurrenceYear)
	if _, err := s.SendText(conv.ID, text, ""); err != nil {
		return err
	}

	sentAt := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.Exec(
		`INSERT INTO patient_birthday_messages (id, patient_id, sent_year, sent_at) VALUES (?, ?, ?, ?)`,
		uuid.NewString(), patientID, occurrenceYear, sentAt,
	)
	return err
}

func renderBirthdayTemplate(template, patientName, birthDate string, occurrenceYear int) string {
	replacer := strings.NewReplacer(
		"{{paciente}}", patientName,
		"{{idade}}", strconv.Itoa(ageAtOccurrence(birthDate, occurrenceYear)),
	)
	return replacer.Replace(template)
}

// ageAtOccurrence calcula a idade que o paciente completou no ano em que o
// aniversário efetivamente caiu (occurrenceYear pode ser o ano anterior ao
// atual, no caso de catch-up logo após a virada do ano).
func ageAtOccurrence(birthDate string, occurrenceYear int) int {
	born, err := time.Parse("2006-01-02", birthDate)
	if err != nil {
		return 0
	}
	return occurrenceYear - born.Year()
}
