package whatsapp

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"

	"odontoarch/internal/appointments"
	"odontoarch/internal/patients"
	"odontoarch/internal/settings"
)

type Service struct {
	db           *sql.DB
	settings     *settings.Service
	patients     *patients.Service
	appointments *appointments.Service
	mediaDir     string
	sc           *sidecar

	// Último status de conexão registrado no log. Sem número conectado o
	// sidecar reenvia "disconnected" a cada poucos segundos; o log só
	// registra quando o status muda.
	statusMu       sync.Mutex
	lastLoggedConn string
}

func NewService(
	db *sql.DB,
	settingsSvc *settings.Service,
	patientsSvc *patients.Service,
	appointmentsSvc *appointments.Service,
	sessionDir string,
	mediaDir string,
	networkPort int,
) *Service {
	return &Service{
		db:           db,
		settings:     settingsSvc,
		patients:     patientsSvc,
		appointments: appointmentsSvc,
		mediaDir:     mediaDir,
		sc:           newSidecar(sessionDir, mediaDir, networkPort),
	}
}

// Start sobe o processo do sidecar em background. Não bloqueia — se o
// sidecar não estiver disponível nesta instalação, a feature inteira vira
// no-op (ver sidecar.start).
func (s *Service) Start(ctx context.Context) {
	s.sc.start(ctx)
}

func (s *Service) Stop() {
	s.sc.stop()
}

// KillOrphanSidecars encerra sidecars do WhatsApp que sobraram de uma
// execução do app que fechou de repente. O atualizador chama antes de
// trocar os executáveis, porque um sidecar desses prende o .exe.old.
func (s *Service) KillOrphanSidecars() {
	if s.sc.available {
		s.sc.killOrphanSidecars()
	}
}

// WebhookToken é o segredo compartilhado que o sidecar inclui em todo
// POST /api/whatsapp/webhook — o handler HTTP usa isso pra validar que a
// chamada realmente veio do processo sidecar deste app.
func (s *Service) WebhookToken() string {
	return s.sc.token
}

func (s *Service) Status() (ConnectionStatus, error) {
	if !s.sc.available {
		return ConnectionStatus{Status: "unavailable"}, nil
	}
	var status ConnectionStatus
	if err := s.sc.getJSON("/status", &status); err != nil {
		// Sidecar fora do ar ou sem responder: a tela mostra o motivo em
		// vez de ficar em "Aguardando QR code...".
		return ConnectionStatus{Status: "offline", Reason: s.sc.offlineReason(err)}, nil
	}
	return status, nil
}

// Restart derruba e sobe de novo o serviço do WhatsApp (botão "Reiniciar
// serviço" em Configurações). A sessão salva continua.
func (s *Service) Restart() error {
	return s.sc.restart(false)
}

// SidecarPath é o executável do sidecar que o app usa ("" se não achou).
func (s *Service) SidecarPath() string {
	if !s.sc.available {
		return ""
	}
	return s.sc.binaryPath
}

// PauseSidecar derruba o sidecar e segura o loop até ResumeSidecar, para o
// botão de atualizar o Baileys trocar o executável.
func (s *Service) PauseSidecar() error { return s.sc.pause(15 * time.Second) }

// ResumeSidecar sobe o sidecar de novo depois de PauseSidecar.
func (s *Service) ResumeSidecar() { s.sc.resume() }

// ResetSession desconecta e gera um QR novo. Com o sidecar respondendo, ele
// mesmo faz o logout (o aparelho some da lista no celular) e apaga a
// sessão; se não responder, o app apaga a sessão salva e sobe o sidecar de
// novo.
func (s *Service) ResetSession() error {
	if !s.sc.available {
		return ErrUnavailable
	}
	if err := s.sc.postJSON("/logout", struct{}{}, nil); err == nil {
		return nil
	} else {
		log.Printf("whatsapp: logout pelo sidecar falhou (%v); apagando a sessão e reiniciando", err)
	}
	return s.sc.restart(true)
}

func (s *Service) QRCode() (string, error) {
	if !s.sc.available {
		return "", nil
	}
	var resp struct {
		QR *string `json:"qr"`
	}
	if err := s.sc.getJSON("/qr", &resp); err != nil {
		return "", err
	}
	if resp.QR == nil {
		return "", nil
	}
	return *resp.QR, nil
}

func (s *Service) Logout() error {
	return s.sc.postJSON("/logout", struct{}{}, nil)
}

// --- conversas ---

func (s *Service) ListConversations() ([]Conversation, error) {
	rows, err := s.db.Query(
		`SELECT c.id, COALESCE(c.patient_id, ''), COALESCE(p.name, ''), c.phone,
		        COALESCE(c.display_name, ''), c.unread_count, COALESCE(c.last_message_at, ''),
		        c.created_at,
		        COALESCE((SELECT m.body FROM whatsapp_messages m
		                  WHERE m.conversation_id = c.id ORDER BY m.created_at DESC LIMIT 1), '')
		 FROM whatsapp_conversations c
		 LEFT JOIN patients p ON p.id = c.patient_id
		 ORDER BY c.last_message_at IS NULL, c.last_message_at DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("listar conversas: %w", err)
	}
	defer rows.Close()

	list := []Conversation{}
	for rows.Next() {
		var c Conversation
		if err := rows.Scan(&c.ID, &c.PatientID, &c.PatientName, &c.Phone, &c.DisplayName,
			&c.UnreadCount, &c.LastMessageAt, &c.CreatedAt, &c.LastMessage); err != nil {
			return nil, fmt.Errorf("ler conversa: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Service) TotalUnread() (int, error) {
	var total int
	err := s.db.QueryRow(`SELECT COALESCE(SUM(unread_count), 0) FROM whatsapp_conversations`).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("somar não lidos: %w", err)
	}
	return total, nil
}

func (s *Service) getConversation(id string) (Conversation, error) {
	var c Conversation
	err := s.db.QueryRow(
		`SELECT c.id, COALESCE(c.patient_id, ''), COALESCE(p.name, ''), c.phone, COALESCE(c.display_name, ''),
		        c.unread_count, COALESCE(c.last_message_at, ''), c.created_at
		 FROM whatsapp_conversations c LEFT JOIN patients p ON p.id = c.patient_id
		 WHERE c.id = ?`, id,
	).Scan(&c.ID, &c.PatientID, &c.PatientName, &c.Phone, &c.DisplayName, &c.UnreadCount, &c.LastMessageAt, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	if err != nil {
		return Conversation{}, fmt.Errorf("buscar conversa: %w", err)
	}
	return c, nil
}

// EnsureConversationForPatient acha ou cria a conversa vinculada a um
// paciente, a partir do telefone cadastrado nele — usado tanto para "iniciar
// conversa" pela tela de Mensagens quanto pelo agendador de lembretes.
func (s *Service) EnsureConversationForPatient(patientID string) (Conversation, error) {
	patient, err := s.patients.Get(patientID)
	if err != nil {
		return Conversation{}, fmt.Errorf("buscar paciente: %w", err)
	}
	if patient.Phone == "" {
		return Conversation{}, ErrPhoneRequired
	}
	return s.ensureConversation(digitsWithCountryCode(patient.Phone), patient.ID, patient.Name)
}

// ensureConversation acha a conversa pelo telefone (comparando pela chave
// canônica, pra não duplicar por causa do 9º dígito) ou cria uma nova.
func (s *Service) ensureConversation(phone, patientID, displayName string) (Conversation, error) {
	key := canonicalPhoneKey(phone)

	rows, err := s.db.Query(`SELECT id, phone FROM whatsapp_conversations`)
	if err != nil {
		return Conversation{}, fmt.Errorf("buscar conversa existente: %w", err)
	}
	var existingID string
	for rows.Next() {
		var id, existingPhone string
		if err := rows.Scan(&id, &existingPhone); err != nil {
			rows.Close()
			return Conversation{}, err
		}
		if canonicalPhoneKey(existingPhone) == key {
			existingID = id
			break
		}
	}
	rows.Close()

	if existingID != "" {
		if patientID != "" {
			if _, err := s.db.Exec(`UPDATE whatsapp_conversations SET patient_id = ? WHERE id = ? AND patient_id IS NULL`, patientID, existingID); err != nil {
				return Conversation{}, fmt.Errorf("vincular paciente à conversa: %w", err)
			}
		}
		return s.getConversation(existingID)
	}

	id := uuid.NewString()
	var patientIDValue interface{}
	if patientID != "" {
		patientIDValue = patientID
	}
	if _, err := s.db.Exec(
		`INSERT INTO whatsapp_conversations (id, patient_id, phone, display_name) VALUES (?, ?, ?, ?)`,
		id, patientIDValue, phone, displayName,
	); err != nil {
		return Conversation{}, fmt.Errorf("criar conversa: %w", err)
	}
	return s.getConversation(id)
}

// matchPatientByPhone tenta achar um paciente cadastrado cujo telefone bate
// com o número de uma conversa recém-criada (mensagem recebida de um número
// novo). Retorna ("", "") se nenhum paciente bater.
func (s *Service) matchPatientByPhone(phone string) (patientID, patientName string) {
	key := canonicalPhoneKey(phone)
	if key == "" {
		return "", ""
	}
	rows, err := s.db.Query(`SELECT id, name, phone FROM patients WHERE phone IS NOT NULL AND phone != ''`)
	if err != nil {
		return "", ""
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, p string
		if err := rows.Scan(&id, &name, &p); err != nil {
			continue
		}
		if canonicalPhoneKey(p) == key {
			return id, name
		}
	}
	return "", ""
}

func (s *Service) LinkPatient(conversationID, patientID string) error {
	var patientIDValue interface{}
	if patientID != "" {
		if _, err := s.patients.Get(patientID); err != nil {
			return fmt.Errorf("paciente inválido: %w", err)
		}
		patientIDValue = patientID
	}
	res, err := s.db.Exec(`UPDATE whatsapp_conversations SET patient_id = ? WHERE id = ?`, patientIDValue, conversationID)
	if err != nil {
		return fmt.Errorf("vincular paciente: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) MarkRead(conversationID string) error {
	res, err := s.db.Exec(`UPDATE whatsapp_conversations SET unread_count = 0 WHERE id = ?`, conversationID)
	if err != nil {
		return fmt.Errorf("marcar como lida: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- mensagens ---

func (s *Service) ListMessages(conversationID string, limit int) ([]Message, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT m.id, m.conversation_id, m.direction, COALESCE(m.body, ''), m.media_path IS NOT NULL,
		        COALESCE(m.media_mime, ''), COALESCE(m.media_original_name, ''), m.status,
		        COALESCE(m.sent_by, ''), COALESCE(u.username, ''), m.created_at
		 FROM whatsapp_messages m
		 LEFT JOIN users u ON u.id = m.sent_by
		 WHERE m.conversation_id = ?
		 ORDER BY m.created_at ASC
		 LIMIT ?`, conversationID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("listar mensagens: %w", err)
	}
	defer rows.Close()

	list := []Message{}
	for rows.Next() {
		var msg Message
		if err := rows.Scan(&msg.ID, &msg.ConversationID, &msg.Direction, &msg.Body, &msg.HasMedia,
			&msg.MediaMime, &msg.MediaOriginalName, &msg.Status, &msg.SentBy, &msg.SentByName, &msg.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler mensagem: %w", err)
		}
		list = append(list, msg)
	}
	return list, rows.Err()
}

func (s *Service) getMessage(id string) (Message, string, error) {
	var msg Message
	var mediaPath sql.NullString
	err := s.db.QueryRow(
		`SELECT id, conversation_id, direction, COALESCE(body, ''), media_path, COALESCE(media_mime, ''),
		        COALESCE(media_original_name, ''), status, COALESCE(sent_by, ''), created_at
		 FROM whatsapp_messages WHERE id = ?`, id,
	).Scan(&msg.ID, &msg.ConversationID, &msg.Direction, &msg.Body, &mediaPath, &msg.MediaMime,
		&msg.MediaOriginalName, &msg.Status, &msg.SentBy, &msg.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, "", ErrMessageNotFound
	}
	if err != nil {
		return Message{}, "", fmt.Errorf("buscar mensagem: %w", err)
	}
	msg.HasMedia = mediaPath.Valid
	return msg, mediaPath.String, nil
}

// MediaFilePath retorna o caminho em disco da mídia de uma mensagem, para
// servir o download (ver httpapi).
func (s *Service) MediaFilePath(messageID string) (Message, string, error) {
	return s.getMessage(messageID)
}

// SendText manda uma mensagem de texto numa conversa existente, disparada
// pelo profissional pela tela de Mensagens.
func (s *Service) SendText(conversationID, text, sentByUserID string) (Message, error) {
	conv, err := s.getConversation(conversationID)
	if err != nil {
		return Message{}, err
	}
	status, err := s.Status()
	if err != nil {
		return Message{}, err
	}
	if status.Status != "connected" {
		return Message{}, ErrNotConnected
	}

	var result struct {
		WaMessageID string `json:"waMessageId"`
	}
	if err := s.sc.postJSON("/messages/send", map[string]string{
		"to":   conv.Phone,
		"text": text,
	}, &result); err != nil {
		return Message{}, fmt.Errorf("enviar mensagem: %w", err)
	}

	return s.recordOutgoingMessage(conv.ID, text, "", "", "", sentByUserID, result.WaMessageID)
}

// SendMedia grava o arquivo em disco (mesmo padrão de internal/documents:
// tipo detectado pelos bytes, nome original só como metadado) e manda pro
// sidecar por caminho de arquivo, não por base64 — evita inflar o payload
// HTTP local com anexos grandes.
func (s *Service) SendMedia(conversationID, originalName, caption, sentByUserID string, content io.Reader) (Message, error) {
	conv, err := s.getConversation(conversationID)
	if err != nil {
		return Message{}, err
	}
	status, err := s.Status()
	if err != nil {
		return Message{}, err
	}
	if status.Status != "connected" {
		return Message{}, ErrNotConnected
	}

	mimeType, storedPath, err := s.saveOutgoingMedia(conversationID, originalName, content)
	if err != nil {
		return Message{}, err
	}

	var result struct {
		WaMessageID string `json:"waMessageId"`
	}
	if err := s.sc.postJSON("/messages/send", map[string]string{
		"to":            conv.Phone,
		"mediaPath":     storedPath,
		"mediaMimeType": mimeType,
		"mediaFileName": originalName,
		"caption":       caption,
	}, &result); err != nil {
		return Message{}, fmt.Errorf("enviar mídia: %w", err)
	}

	return s.recordOutgoingMessage(conv.ID, caption, storedPath, mimeType, originalName, sentByUserID, result.WaMessageID)
}

func (s *Service) saveOutgoingMedia(conversationID, originalName string, content io.Reader) (mimeType, storedPath string, err error) {
	sniff := make([]byte, 512)
	n, readErr := io.ReadFull(content, sniff)
	if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) {
		return "", "", fmt.Errorf("ler arquivo: %w", readErr)
	}
	sniff = sniff[:n]
	mimeType = http.DetectContentType(sniff)
	content = io.MultiReader(bytes.NewReader(sniff), content)

	ext := filepath.Ext(originalName)
	if ext == "" {
		if exts, _ := mime.ExtensionsByType(mimeType); len(exts) > 0 {
			ext = exts[0]
		}
	}

	dir := filepath.Join(s.mediaDir, "outgoing")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", fmt.Errorf("criar diretório de mídia: %w", err)
	}
	fileName := uuid.NewString() + ext
	absPath := filepath.Join(dir, fileName)

	out, err := os.OpenFile(absPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return "", "", fmt.Errorf("criar arquivo: %w", err)
	}
	defer out.Close()
	if _, err := io.Copy(out, content); err != nil {
		os.Remove(absPath)
		return "", "", fmt.Errorf("salvar arquivo: %w", err)
	}
	return mimeType, absPath, nil
}

func (s *Service) recordOutgoingMessage(conversationID, body, mediaPath, mediaMime, mediaOriginalName, sentByUserID, waMessageID string) (Message, error) {
	id := uuid.NewString()
	now := time.Now().Format("2006-01-02T15:04:05.000Z")

	var mediaPathValue, mediaMimeValue, mediaOriginalNameValue, sentByValue, waMessageIDValue interface{}
	if mediaPath != "" {
		mediaPathValue = mediaPath
		mediaMimeValue = mediaMime
		mediaOriginalNameValue = mediaOriginalName
	}
	if sentByUserID != "" {
		sentByValue = sentByUserID
	}
	if waMessageID != "" {
		waMessageIDValue = waMessageID
	}

	if _, err := s.db.Exec(
		`INSERT INTO whatsapp_messages (id, conversation_id, direction, body, media_path, media_mime,
		        media_original_name, status, wa_message_id, sent_by)
		 VALUES (?, ?, 'out', ?, ?, ?, ?, 'sent', ?, ?)`,
		id, conversationID, nullIfEmpty(body), mediaPathValue, mediaMimeValue, mediaOriginalNameValue,
		waMessageIDValue, sentByValue,
	); err != nil {
		return Message{}, fmt.Errorf("gravar mensagem: %w", err)
	}
	if _, err := s.db.Exec(`UPDATE whatsapp_conversations SET last_message_at = ? WHERE id = ?`, now, conversationID); err != nil {
		return Message{}, fmt.Errorf("atualizar conversa: %w", err)
	}

	msg, _, err := s.getMessage(id)
	return msg, err
}

func nullIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
