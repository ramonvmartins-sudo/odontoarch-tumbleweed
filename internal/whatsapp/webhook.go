package whatsapp

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
)

// webhookEvent espelha o formato enviado pelo sidecar
// (whatsapp-sidecar/src/webhook.ts) — um envelope só com "type" e os campos
// relevantes para aquele tipo.
type webhookEvent struct {
	Type string `json:"type"`

	// connection
	Status string `json:"status"`
	QR     string `json:"qr"`
	Phone  string `json:"phone"`

	// message.in
	ConversationPhone string `json:"conversationPhone"`
	DisplayName       string `json:"displayName"`
	WaMessageID       string `json:"waMessageId"`
	Body              string `json:"body"`
	MediaPath         string `json:"mediaPath"`
	MediaMime         string `json:"mediaMime"`
	MediaOriginalName string `json:"mediaOriginalName"`
	Timestamp         int64  `json:"timestamp"`

	// message.status (reusa Status acima com outro conjunto de valores)
}

// HandleWebhook processa o corpo bruto de POST /api/whatsapp/webhook. A
// validação de origem (loopback + token) é responsabilidade do handler HTTP
// (internal/httpapi) — aqui só interpretamos o evento.
// logConnectionStatus registra o status de conexão só quando ele muda (ver
// Service.lastLoggedConn).
func (s *Service) logConnectionStatus(status string) {
	s.statusMu.Lock()
	changed := status != s.lastLoggedConn
	s.lastLoggedConn = status
	s.statusMu.Unlock()
	if changed {
		log.Printf("whatsapp: status de conexão -> %s", status)
	}
}

func (s *Service) HandleWebhook(body []byte) error {
	var event webhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("decodificar evento do sidecar: %w", err)
	}

	switch event.Type {
	case "connection":
		s.logConnectionStatus(event.Status)
		return nil
	case "message.in":
		return s.handleIncomingMessage(event)
	case "message.status":
		return s.handleMessageStatus(event)
	default:
		log.Printf("whatsapp: evento de webhook desconhecido: %s", event.Type)
		return nil
	}
}

func (s *Service) handleIncomingMessage(event webhookEvent) error {
	patientID, patientName := s.matchPatientByPhone(event.ConversationPhone)
	displayName := event.DisplayName
	if patientName != "" {
		displayName = patientName
	}

	conv, err := s.ensureConversation(event.ConversationPhone, patientID, displayName)
	if err != nil {
		return fmt.Errorf("preparar conversa: %w", err)
	}

	when := time.Now()
	if event.Timestamp > 0 {
		when = time.Unix(event.Timestamp, 0)
	}
	createdAt := when.UTC().Format("2006-01-02T15:04:05.000Z")

	var mediaPathValue, mediaMimeValue, mediaOriginalNameValue interface{}
	if event.MediaPath != "" {
		mediaPathValue = event.MediaPath
		mediaMimeValue = event.MediaMime
		mediaOriginalNameValue = event.MediaOriginalName
	}

	if _, err := s.db.Exec(
		`INSERT INTO whatsapp_messages (id, conversation_id, direction, body, media_path, media_mime,
		        media_original_name, status, wa_message_id, created_at)
		 VALUES (?, ?, 'in', ?, ?, ?, ?, 'delivered', ?, ?)`,
		uuid.NewString(), conv.ID, nullIfEmpty(event.Body), mediaPathValue, mediaMimeValue, mediaOriginalNameValue,
		nullIfEmpty(event.WaMessageID), createdAt,
	); err != nil {
		return fmt.Errorf("gravar mensagem recebida: %w", err)
	}

	if _, err := s.db.Exec(
		`UPDATE whatsapp_conversations SET last_message_at = ?, unread_count = unread_count + 1 WHERE id = ?`,
		createdAt, conv.ID,
	); err != nil {
		return fmt.Errorf("atualizar conversa: %w", err)
	}
	return nil
}

func (s *Service) handleMessageStatus(event webhookEvent) error {
	res, err := s.db.Exec(
		`UPDATE whatsapp_messages SET status = ? WHERE wa_message_id = ?`,
		event.Status, event.WaMessageID,
	)
	if err != nil {
		return fmt.Errorf("atualizar status da mensagem: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// mensagem que não veio desta instância (ex: mandada por outro
		// dispositivo do mesmo WhatsApp) — não é erro, só não há o que
		// atualizar.
		return nil
	}
	return nil
}
