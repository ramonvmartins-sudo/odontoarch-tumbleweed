package settings

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ClinicHours define o expediente da clínica, usado pela Agenda para montar
// a grade de horários disponíveis para agendamento.
type ClinicHours struct {
	StartTime           string `json:"startTime"`           // "08:00"
	EndTime             string `json:"endTime"`             // "18:00"
	LunchStart          string `json:"lunchStart"`          // "12:00"
	LunchEnd            string `json:"lunchEnd"`            // "13:00"
	SlotDurationMinutes int    `json:"slotDurationMinutes"` // 30
}

var defaultClinicHours = ClinicHours{
	StartTime:           "08:00",
	EndTime:             "18:00",
	LunchStart:          "12:00",
	LunchEnd:            "13:00",
	SlotDurationMinutes: 30,
}

const (
	keyStartTime  = "clinic_start_time"
	keyEndTime    = "clinic_end_time"
	keyLunchStart = "lunch_start_time"
	keyLunchEnd   = "lunch_end_time"
	keySlotDur    = "slot_duration_minutes"
)

// CalDAVSettings guarda a conexão (opcional) com um servidor CalDAV usado
// para sincronizar a Agenda — uma conta única para a clínica toda, com um
// calendário por profissional (ver internal/calendarsync). A senha é
// gravada como está na mesma tabela local que já guarda todos os dados
// clínicos, sem camada extra de criptografia — consistente com o modelo de
// ameaça do app (arquivo SQLite local único).
type CalDAVSettings struct {
	Enabled  bool   `json:"enabled"`
	BaseURL  string `json:"baseUrl"`
	Username string `json:"username"`
	Password string `json:"password"`
}

const (
	keyCalDAVEnabled  = "caldav_enabled"
	keyCalDAVBaseURL  = "caldav_base_url"
	keyCalDAVUsername = "caldav_username"
	keyCalDAVPassword = "caldav_password"
)

// GetCalDAVSettings lê a configuração do CalDAV, desabilitada por padrão
// enquanto nada tiver sido gravado ainda.
func (s *Service) GetCalDAVSettings() (CalDAVSettings, error) {
	rows, err := s.db.Query(
		`SELECT key, value FROM app_settings WHERE key IN (?, ?, ?, ?)`,
		keyCalDAVEnabled, keyCalDAVBaseURL, keyCalDAVUsername, keyCalDAVPassword,
	)
	if err != nil {
		return CalDAVSettings{}, fmt.Errorf("consultar configuração do CalDAV: %w", err)
	}
	defer rows.Close()

	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return CalDAVSettings{}, fmt.Errorf("ler configuração do CalDAV: %w", err)
		}
		values[k] = v
	}
	if err := rows.Err(); err != nil {
		return CalDAVSettings{}, err
	}

	return CalDAVSettings{
		Enabled:  values[keyCalDAVEnabled] == "1",
		BaseURL:  values[keyCalDAVBaseURL],
		Username: values[keyCalDAVUsername],
		Password: values[keyCalDAVPassword],
	}, nil
}

// UpdateCalDAVSettings valida e grava a configuração do CalDAV. Se
// newSettings.Password vier vazio, a senha já gravada é mantida (evita
// obrigar o frontend a reenviar/reexibir a senha atual a cada salvamento).
// O chamador (httpapi) sempre roda EnsureCalendars+backfill+SyncAll de novo
// quando newSettings.Enabled é true — inclusive quando o CalDAV já estava
// habilitado, para que corrigir uma URL/senha errada numa tentativa anterior
// e salvar de novo realmente tente reconectar, em vez de ficar "habilitado"
// mas nunca mais tentar de verdade.
func (s *Service) UpdateCalDAVSettings(newSettings CalDAVSettings) (CalDAVSettings, error) {
	current, err := s.GetCalDAVSettings()
	if err != nil {
		return CalDAVSettings{}, err
	}

	if newSettings.Enabled {
		if newSettings.BaseURL == "" || newSettings.Username == "" {
			return CalDAVSettings{}, errors.New("URL base e usuário do CalDAV são obrigatórios")
		}
		if newSettings.Password == "" {
			newSettings.Password = current.Password
		}
		if newSettings.Password == "" {
			return CalDAVSettings{}, errors.New("senha do CalDAV é obrigatória")
		}
	}

	tx, err := s.db.Begin()
	if err != nil {
		return CalDAVSettings{}, fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	enabledValue := "0"
	if newSettings.Enabled {
		enabledValue = "1"
	}
	entries := map[string]string{
		keyCalDAVEnabled:  enabledValue,
		keyCalDAVBaseURL:  newSettings.BaseURL,
		keyCalDAVUsername: newSettings.Username,
		keyCalDAVPassword: newSettings.Password,
	}
	for key, value := range entries {
		if _, err := tx.Exec(
			`INSERT OR REPLACE INTO app_settings (key, value) VALUES (?, ?)`, key, value,
		); err != nil {
			return CalDAVSettings{}, fmt.Errorf("gravar configuração do CalDAV: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return CalDAVSettings{}, fmt.Errorf("confirmar transação: %w", err)
	}

	return newSettings, nil
}

// ReminderSettings configura o lembrete automático de consulta enviado por
// WhatsApp (ver internal/whatsapp). O template aceita os placeholders
// {{paciente}}, {{data}}, {{hora}} e {{profissional}}, substituídos na hora
// do envio.
type ReminderSettings struct {
	Enabled             bool   `json:"enabled"`
	MessageTemplate     string `json:"messageTemplate"`
	SendTime            string `json:"sendTime"`            // "HH:MM", horário do dia em que os lembretes saem
	DaysBefore          int    `json:"daysBefore"`          // quantos dias antes da consulta o lembrete começa a ser elegível
	RepeatMode          string `json:"repeatMode"`          // "once" | "repeat"
	RepeatFrequencyDays int    `json:"repeatFrequencyDays"` // só relevante quando RepeatMode == "repeat"
}

var defaultReminderSettings = ReminderSettings{
	Enabled:             false,
	MessageTemplate:     "Olá {{paciente}}, passando para lembrar da sua consulta em {{data}} às {{hora}}. Até lá!",
	SendTime:            "09:00",
	DaysBefore:          1,
	RepeatMode:          "once",
	RepeatFrequencyDays: 1,
}

const (
	keyReminderEnabled    = "reminder_enabled"
	keyReminderTemplate   = "reminder_message_template"
	keyReminderSendTime   = "reminder_send_time"
	keyReminderDaysBefore = "reminder_days_before"
	keyReminderRepeatMode = "reminder_repeat_mode"
	keyReminderRepeatFreq = "reminder_repeat_frequency_days"
)

// GetReminderSettings lê a configuração do lembrete de consulta, com os
// defaults acima enquanto nada tiver sido gravado (feature desabilitada por
// padrão).
func (s *Service) GetReminderSettings() (ReminderSettings, error) {
	rows, err := s.db.Query(
		`SELECT key, value FROM app_settings WHERE key IN (?, ?, ?, ?, ?, ?)`,
		keyReminderEnabled, keyReminderTemplate, keyReminderSendTime,
		keyReminderDaysBefore, keyReminderRepeatMode, keyReminderRepeatFreq,
	)
	if err != nil {
		return ReminderSettings{}, fmt.Errorf("consultar configuração de lembrete: %w", err)
	}
	defer rows.Close()

	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return ReminderSettings{}, fmt.Errorf("ler configuração de lembrete: %w", err)
		}
		values[k] = v
	}
	if err := rows.Err(); err != nil {
		return ReminderSettings{}, err
	}

	settings := defaultReminderSettings
	if v, ok := values[keyReminderEnabled]; ok {
		settings.Enabled = v == "1"
	}
	if v, ok := values[keyReminderTemplate]; ok {
		settings.MessageTemplate = v
	}
	if v, ok := values[keyReminderSendTime]; ok {
		settings.SendTime = v
	}
	if v, ok := values[keyReminderDaysBefore]; ok {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			settings.DaysBefore = n
		}
	}
	if v, ok := values[keyReminderRepeatMode]; ok {
		settings.RepeatMode = v
	}
	if v, ok := values[keyReminderRepeatFreq]; ok {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			settings.RepeatFrequencyDays = n
		}
	}
	return settings, nil
}

func (s *Service) validateReminderSettings(r ReminderSettings) error {
	if !r.Enabled {
		return nil
	}
	if r.MessageTemplate == "" {
		return errors.New("mensagem do lembrete é obrigatória")
	}
	if r.SendTime == "" {
		return errors.New("horário de envio é obrigatório")
	}
	if r.DaysBefore < 0 {
		return errors.New("dias de antecedência não pode ser negativo")
	}
	if r.RepeatMode != "once" && r.RepeatMode != "repeat" {
		return errors.New("modo de repetição inválido")
	}
	if r.RepeatMode == "repeat" && r.RepeatFrequencyDays < 1 {
		return errors.New("frequência de repetição deve ser de pelo menos 1 dia")
	}
	return nil
}

// UpdateReminderSettings valida e grava a configuração do lembrete de
// consulta.
func (s *Service) UpdateReminderSettings(newSettings ReminderSettings) (ReminderSettings, error) {
	if err := s.validateReminderSettings(newSettings); err != nil {
		return ReminderSettings{}, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return ReminderSettings{}, fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	enabledValue := "0"
	if newSettings.Enabled {
		enabledValue = "1"
	}
	entries := map[string]string{
		keyReminderEnabled:    enabledValue,
		keyReminderTemplate:   newSettings.MessageTemplate,
		keyReminderSendTime:   newSettings.SendTime,
		keyReminderDaysBefore: fmt.Sprintf("%d", newSettings.DaysBefore),
		keyReminderRepeatMode: newSettings.RepeatMode,
		keyReminderRepeatFreq: fmt.Sprintf("%d", newSettings.RepeatFrequencyDays),
	}
	for key, value := range entries {
		if _, err := tx.Exec(
			`INSERT OR REPLACE INTO app_settings (key, value) VALUES (?, ?)`, key, value,
		); err != nil {
			return ReminderSettings{}, fmt.Errorf("gravar configuração de lembrete: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return ReminderSettings{}, fmt.Errorf("confirmar transação: %w", err)
	}
	return newSettings, nil
}

// BirthdaySettings configura as mensagens automáticas de aniversário
// enviadas por WhatsApp (ver internal/whatsapp). MessageTemplate é usada
// quando o envio acontece no próprio dia do aniversário; LateMessageTemplate
// é usada quando o app estava fechado no dia certo e a mensagem sai
// atrasada. Ambos os templates aceitam os placeholders {{paciente}} e
// {{idade}}.
type BirthdaySettings struct {
	Enabled             bool   `json:"enabled"`
	MessageTemplate     string `json:"messageTemplate"`
	LateMessageTemplate string `json:"lateMessageTemplate"`
	SendTime            string `json:"sendTime"` // "HH:MM", horário do dia em que as mensagens saem
}

var defaultBirthdaySettings = BirthdaySettings{
	Enabled:             false,
	MessageTemplate:     "Feliz aniversário, {{paciente}}! 🎉 A equipe deseja um dia maravilhoso e muita saúde.",
	LateMessageTemplate: "Feliz aniversário atrasado, {{paciente}}! 🎉 Sentimos sua falta na data certa, mas desejamos tudo de bom.",
	SendTime:            "09:00",
}

const (
	keyBirthdayEnabled      = "birthday_enabled"
	keyBirthdayTemplate     = "birthday_message_template"
	keyBirthdayLateTemplate = "birthday_late_message_template"
	keyBirthdaySendTime     = "birthday_send_time"
)

// GetBirthdaySettings lê a configuração da mensagem de aniversário, com os
// defaults acima enquanto nada tiver sido gravado (feature desabilitada por
// padrão).
func (s *Service) GetBirthdaySettings() (BirthdaySettings, error) {
	rows, err := s.db.Query(
		`SELECT key, value FROM app_settings WHERE key IN (?, ?, ?, ?)`,
		keyBirthdayEnabled, keyBirthdayTemplate, keyBirthdayLateTemplate, keyBirthdaySendTime,
	)
	if err != nil {
		return BirthdaySettings{}, fmt.Errorf("consultar configuração de aniversário: %w", err)
	}
	defer rows.Close()

	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return BirthdaySettings{}, fmt.Errorf("ler configuração de aniversário: %w", err)
		}
		values[k] = v
	}
	if err := rows.Err(); err != nil {
		return BirthdaySettings{}, err
	}

	settings := defaultBirthdaySettings
	if v, ok := values[keyBirthdayEnabled]; ok {
		settings.Enabled = v == "1"
	}
	if v, ok := values[keyBirthdayTemplate]; ok {
		settings.MessageTemplate = v
	}
	if v, ok := values[keyBirthdayLateTemplate]; ok {
		settings.LateMessageTemplate = v
	}
	if v, ok := values[keyBirthdaySendTime]; ok {
		settings.SendTime = v
	}
	return settings, nil
}

func (s *Service) validateBirthdaySettings(b BirthdaySettings) error {
	if !b.Enabled {
		return nil
	}
	if b.MessageTemplate == "" {
		return errors.New("mensagem de aniversário é obrigatória")
	}
	if b.LateMessageTemplate == "" {
		return errors.New("mensagem de aniversário atrasada é obrigatória")
	}
	if b.SendTime == "" {
		return errors.New("horário de envio é obrigatório")
	}
	return nil
}

// UpdateBirthdaySettings valida e grava a configuração da mensagem de
// aniversário.
func (s *Service) UpdateBirthdaySettings(newSettings BirthdaySettings) (BirthdaySettings, error) {
	if err := s.validateBirthdaySettings(newSettings); err != nil {
		return BirthdaySettings{}, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return BirthdaySettings{}, fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	enabledValue := "0"
	if newSettings.Enabled {
		enabledValue = "1"
	}
	entries := map[string]string{
		keyBirthdayEnabled:      enabledValue,
		keyBirthdayTemplate:     newSettings.MessageTemplate,
		keyBirthdayLateTemplate: newSettings.LateMessageTemplate,
		keyBirthdaySendTime:     newSettings.SendTime,
	}
	for key, value := range entries {
		if _, err := tx.Exec(
			`INSERT OR REPLACE INTO app_settings (key, value) VALUES (?, ?)`, key, value,
		); err != nil {
			return BirthdaySettings{}, fmt.Errorf("gravar configuração de aniversário: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return BirthdaySettings{}, fmt.Errorf("confirmar transação: %w", err)
	}
	return newSettings, nil
}

type Service struct {
	db      *sql.DB
	logoDir string
}

func NewService(db *sql.DB, logoDir string) *Service {
	return &Service{db: db, logoDir: logoDir}
}

const keyClinicLogoPath = "clinic_logo_path"

// GetLogoPath retorna o caminho absoluto do arquivo de logomarca da clínica
// (papel timbrado), ou "" se nenhuma tiver sido configurada ainda.
func (s *Service) GetLogoPath() (string, error) {
	var path string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, keyClinicLogoPath).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("consultar logo da clínica: %w", err)
	}
	return path, nil
}

// UploadLogo grava a logomarca da clínica em disco (um único arquivo,
// sobrescrevendo qualquer um anterior) e registra o caminho em
// app_settings, para ser usada como papel timbrado em todo PDF gerado.
func (s *Service) UploadLogo(r io.Reader, ext string) (string, error) {
	old, err := s.GetLogoPath()
	if err != nil {
		return "", err
	}
	if old != "" && old != filepath.Join(s.logoDir, "logo"+ext) {
		_ = os.Remove(old)
	}

	path := filepath.Join(s.logoDir, "logo"+ext)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("gravar logo da clínica: %w", err)
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return "", fmt.Errorf("gravar logo da clínica: %w", err)
	}

	if _, err := s.db.Exec(
		`INSERT OR REPLACE INTO app_settings (key, value) VALUES (?, ?)`, keyClinicLogoPath, path,
	); err != nil {
		return "", fmt.Errorf("gravar configuração da logo: %w", err)
	}
	return path, nil
}

// RemoveLogo apaga a logomarca configurada, se houver — os PDFs voltam a
// ser gerados sem papel timbrado.
func (s *Service) RemoveLogo() error {
	path, err := s.GetLogoPath()
	if err != nil {
		return err
	}
	if path != "" {
		_ = os.Remove(path)
	}
	if _, err := s.db.Exec(`DELETE FROM app_settings WHERE key = ?`, keyClinicLogoPath); err != nil {
		return fmt.Errorf("remover configuração da logo: %w", err)
	}
	return nil
}

// GetClinicHours lê o horário configurado em app_settings, usando os
// defaults para qualquer chave ainda não gravada (ex: primeira execução,
// antes de o usuário configurar nada em Configurações).
func (s *Service) GetClinicHours() (ClinicHours, error) {
	rows, err := s.db.Query(
		`SELECT key, value FROM app_settings WHERE key IN (?, ?, ?, ?, ?)`,
		keyStartTime, keyEndTime, keyLunchStart, keyLunchEnd, keySlotDur,
	)
	if err != nil {
		return ClinicHours{}, fmt.Errorf("consultar horário da clínica: %w", err)
	}
	defer rows.Close()

	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return ClinicHours{}, fmt.Errorf("ler horário da clínica: %w", err)
		}
		values[k] = v
	}
	if err := rows.Err(); err != nil {
		return ClinicHours{}, err
	}

	hours := defaultClinicHours
	if v, ok := values[keyStartTime]; ok {
		hours.StartTime = v
	}
	if v, ok := values[keyEndTime]; ok {
		hours.EndTime = v
	}
	if v, ok := values[keyLunchStart]; ok {
		hours.LunchStart = v
	}
	if v, ok := values[keyLunchEnd]; ok {
		hours.LunchEnd = v
	}
	if v, ok := values[keySlotDur]; ok {
		var minutes int
		if _, err := fmt.Sscanf(v, "%d", &minutes); err == nil {
			hours.SlotDurationMinutes = minutes
		}
	}
	return hours, nil
}

func (s *Service) validate(h ClinicHours) error {
	if h.StartTime == "" || h.EndTime == "" || h.LunchStart == "" || h.LunchEnd == "" {
		return errors.New("horários são obrigatórios")
	}
	if h.EndTime <= h.StartTime {
		return errors.New("horário de término deve ser depois do início")
	}
	if h.LunchEnd <= h.LunchStart {
		return errors.New("horário de término do almoço deve ser depois do início")
	}
	if h.LunchStart < h.StartTime || h.LunchEnd > h.EndTime {
		return errors.New("horário de almoço deve estar dentro do expediente")
	}
	if h.SlotDurationMinutes < 1 || h.SlotDurationMinutes > 240 {
		return errors.New("duração da consulta deve ser entre 1 e 240 minutos")
	}
	return nil
}

// UpdateClinicHours valida e grava o horário configurado, substituindo o
// que já existia (upsert simples já que `key` é PRIMARY KEY).
func (s *Service) UpdateClinicHours(h ClinicHours) (ClinicHours, error) {
	if err := s.validate(h); err != nil {
		return ClinicHours{}, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return ClinicHours{}, fmt.Errorf("iniciar transação: %w", err)
	}
	defer tx.Rollback()

	entries := map[string]string{
		keyStartTime:  h.StartTime,
		keyEndTime:    h.EndTime,
		keyLunchStart: h.LunchStart,
		keyLunchEnd:   h.LunchEnd,
		keySlotDur:    fmt.Sprintf("%d", h.SlotDurationMinutes),
	}
	for key, value := range entries {
		if _, err := tx.Exec(
			`INSERT OR REPLACE INTO app_settings (key, value) VALUES (?, ?)`, key, value,
		); err != nil {
			return ClinicHours{}, fmt.Errorf("gravar horário da clínica: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return ClinicHours{}, fmt.Errorf("confirmar transação: %w", err)
	}
	return h, nil
}
