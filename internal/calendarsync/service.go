// Package calendarsync sincroniza a Agenda do app com um servidor CalDAV
// (ex: Nextcloud) — uma conta CalDAV única para a clínica, com um
// calendário por profissional. É inteiramente opcional: toda função pública
// checa primeiro se o CalDAV está habilitado em internal/settings e vira
// no-op instantâneo se não estiver, então nada aqui afeta quem não usa a
// funcionalidade.
package calendarsync

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
	"github.com/google/uuid"

	"odontoarch/internal/appointments"
	"odontoarch/internal/auth"
	"odontoarch/internal/settings"
)

type Service struct {
	db           *sql.DB
	settings     *settings.Service
	auth         *auth.Service
	appointments *appointments.Service
}

func NewService(db *sql.DB, settingsSvc *settings.Service, authSvc *auth.Service, appointmentsSvc *appointments.Service) *Service {
	return &Service{db: db, settings: settingsSvc, auth: authSvc, appointments: appointmentsSvc}
}

type Result struct {
	Pushed   int `json:"pushed"`
	Imported int `json:"imported"`
}

// client monta um cliente CalDAV autenticado a partir da configuração
// salva. ok=false (sem erro) quando o CalDAV está desabilitado — o estado
// padrão do app.
func (s *Service) client() (*caldav.Client, settings.CalDAVSettings, bool, error) {
	cfg, err := s.settings.GetCalDAVSettings()
	if err != nil {
		return nil, settings.CalDAVSettings{}, false, err
	}
	if !cfg.Enabled {
		return nil, cfg, false, nil
	}
	httpClient := webdav.HTTPClientWithBasicAuth(http.DefaultClient, cfg.Username, cfg.Password)
	c, err := caldav.NewClient(httpClient, cfg.BaseURL)
	if err != nil {
		return nil, cfg, false, fmt.Errorf("conectar ao servidor CalDAV: %w", err)
	}
	return c, cfg, true, nil
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(username string) string {
	s := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(username), "-"), "-")
	if s == "" {
		s = "profissional"
	}
	return s
}

// EnsureCalendars garante que todo usuário do app tenha um calendário
// próprio no CalDAV, criando os que faltarem — inclusive retroativamente,
// para usuários cadastrados antes do CalDAV ser habilitado.
func (s *Service) EnsureCalendars(ctx context.Context) error {
	c, cfg, ok, err := s.client()
	if err != nil || !ok {
		return err
	}
	users, err := s.auth.ListUsers()
	if err != nil {
		return err
	}
	var firstErr error
	for _, u := range users {
		if err := s.ensureCalendarForUser(ctx, c, cfg, u); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("calendário de %s: %w", u.Username, err)
		}
	}
	return firstErr
}

// EnsureCalendarForUser garante o calendário de um único usuário — chamado
// logo após a criação de um usuário novo (best-effort: se o CalDAV estiver
// fora do ar, o usuário ainda é criado normalmente).
func (s *Service) EnsureCalendarForUser(ctx context.Context, u auth.User) error {
	c, cfg, ok, err := s.client()
	if err != nil || !ok {
		return err
	}
	return s.ensureCalendarForUser(ctx, c, cfg, u)
}

func (s *Service) ensureCalendarForUser(ctx context.Context, c *caldav.Client, cfg settings.CalDAVSettings, u auth.User) error {
	var existing string
	err := s.db.QueryRow(`SELECT calendar_url FROM caldav_calendars WHERE user_id = ?`, u.ID).Scan(&existing)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}

	principal, err := c.FindCurrentUserPrincipal(ctx)
	if err != nil {
		return fmt.Errorf("descobrir usuário principal do CalDAV: %w", err)
	}
	homeSet, err := c.FindCalendarHomeSet(ctx, principal)
	if err != nil {
		return fmt.Errorf("descobrir calendar home set: %w", err)
	}

	calendarPath := strings.TrimSuffix(homeSet, "/") + "/" + slugify(u.Username) + "/"
	if err := mkcalendar(ctx, cfg, calendarPath, "OdontoArch — "+u.Username); err != nil {
		return err
	}

	_, err = s.db.Exec(
		`INSERT INTO caldav_calendars (id, user_id, calendar_url, created_at) VALUES (?, ?, ?, ?)`,
		uuid.NewString(), u.ID, calendarPath, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("gravar mapeamento do calendário: %w", err)
	}
	return nil
}

// mkcalendar cria a coleção do calendário via MKCALENDAR (RFC 4791 §5.3.1) —
// não exposto pelo cliente da lib, então a requisição é montada na mão.
// Trata "já existe" (405/409) como sucesso, para ser idempotente.
func mkcalendar(ctx context.Context, cfg settings.CalDAVSettings, calendarPath, displayName string) error {
	base, err := url.Parse(cfg.BaseURL)
	if err != nil {
		return fmt.Errorf("URL base do CalDAV inválida: %w", err)
	}
	ref, err := url.Parse(calendarPath)
	if err != nil {
		return fmt.Errorf("caminho do calendário inválido: %w", err)
	}
	target := base.ResolveReference(ref)

	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(displayName)); err != nil {
		return err
	}
	body := `<?xml version="1.0" encoding="utf-8" ?>` +
		`<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">` +
		`<D:set><D:prop><D:displayname>` + escaped.String() + `</D:displayname></D:prop></D:set>` +
		`</C:mkcalendar>`

	req, err := http.NewRequestWithContext(ctx, "MKCALENDAR", target.String(), strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.SetBasicAuth(cfg.Username, cfg.Password)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("criar calendário no CalDAV: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusCreated, http.StatusMethodNotAllowed, http.StatusConflict:
		return nil
	default:
		return fmt.Errorf("MKCALENDAR retornou status %d", resp.StatusCode)
	}
}
