package whatsapp

import "errors"

type Conversation struct {
	ID            string `json:"id"`
	PatientID     string `json:"patientId,omitempty"`
	PatientName   string `json:"patientName,omitempty"`
	Phone         string `json:"phone"`
	DisplayName   string `json:"displayName,omitempty"`
	UnreadCount   int    `json:"unreadCount"`
	LastMessageAt string `json:"lastMessageAt,omitempty"`
	LastMessage   string `json:"lastMessage,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

type Message struct {
	ID                string `json:"id"`
	ConversationID    string `json:"conversationId"`
	Direction         string `json:"direction"` // in | out
	Body              string `json:"body,omitempty"`
	HasMedia          bool   `json:"hasMedia"`
	MediaMime         string `json:"mediaMime,omitempty"`
	MediaOriginalName string `json:"mediaOriginalName,omitempty"`
	Status            string `json:"status"`
	SentBy            string `json:"sentBy,omitempty"`
	SentByName        string `json:"sentByName,omitempty"`
	CreatedAt         string `json:"createdAt"`
}

// ConnectionStatus espelha o retorno de GET /status do sidecar.
type ConnectionStatus struct {
	Status string `json:"status"` // connecting | qr | connected | disconnected | unavailable | offline
	Phone  string `json:"phone,omitempty"`
	// Reason explica por que não está conectado (vem do sidecar, ou do app
	// quando o sidecar não responde).
	Reason string `json:"reason,omitempty"`
	// BaileysVersion é a versão da biblioteca do WhatsApp no sidecar.
	BaileysVersion string `json:"baileysVersion,omitempty"`
}

var (
	ErrNotFound         = errors.New("conversa não encontrada")
	ErrMessageNotFound  = errors.New("mensagem não encontrada")
	ErrUnavailable      = errors.New("WhatsApp indisponível — o componente de conexão (sidecar) não foi encontrado nesta instalação")
	ErrNotConnected     = errors.New("WhatsApp não está conectado — escaneie o QR code em Configurações")
	ErrPhoneRequired    = errors.New("paciente não tem telefone cadastrado")
	ErrUnsupportedMedia = errors.New("tipo de arquivo não suportado")
)
