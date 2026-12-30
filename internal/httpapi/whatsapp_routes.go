package httpapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"odontoarch/internal/settings"
	"odontoarch/internal/whatsapp"
)

const maxWhatsAppMediaSize = 16 << 20 // 16MB — teto de mídia do próprio WhatsApp

func (h *Handler) handleWhatsAppStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.deps.WhatsApp.Status()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) handleWhatsAppQR(w http.ResponseWriter, r *http.Request) {
	qr, err := h.deps.WhatsApp.QRCode()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"qr": qr})
}

func (h *Handler) handleWhatsAppLogout(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.WhatsApp.Logout(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleWhatsAppRestart derruba e sobe de novo o serviço do WhatsApp
// (botão "Reiniciar serviço").
func (h *Handler) handleWhatsAppRestart(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.WhatsApp.Restart(); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, whatsapp.ErrUnavailable) {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleWhatsAppReset desconecta e gera QR novo (botão "Desconectar e gerar
// novo QR"), mesmo com o serviço do WhatsApp fora do ar.
func (h *Handler) handleWhatsAppReset(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.WhatsApp.ResetSession(); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, whatsapp.ErrUnavailable) {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleWhatsAppConversationsList(w http.ResponseWriter, r *http.Request) {
	list, err := h.deps.WhatsApp.ListConversations()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleWhatsAppUnreadCount(w http.ResponseWriter, r *http.Request) {
	total, err := h.deps.WhatsApp.TotalUnread()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"unread": total})
}

// handleWhatsAppConversationStart acha ou cria a conversa de um paciente
// (pelo telefone cadastrado nele) — usado pela tela de Mensagens para
// iniciar uma conversa nova a partir da busca de pacientes.
func (h *Handler) handleWhatsAppConversationStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PatientID string `json:"patientId"`
	}
	if err := decodeJSON(r, &body); err != nil || body.PatientID == "" {
		writeError(w, http.StatusBadRequest, "patientId é obrigatório")
		return
	}
	conv, err := h.deps.WhatsApp.EnsureConversationForPatient(body.PatientID)
	if err != nil {
		if errors.Is(err, whatsapp.ErrPhoneRequired) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, conv)
}

func (h *Handler) handleWhatsAppMessagesList(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	list, err := h.deps.WhatsApp.ListMessages(id, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleWhatsAppMessageSend(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	userID := userFromContext(r).ID

	contentType := r.Header.Get("Content-Type")
	var (
		msg whatsapp.Message
		err error
	)

	if strings.HasPrefix(contentType, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxWhatsAppMediaSize)
		if parseErr := r.ParseMultipartForm(maxWhatsAppMediaSize); parseErr != nil {
			writeError(w, http.StatusBadRequest, "arquivo inválido ou maior que 16MB")
			return
		}
		file, header, fileErr := r.FormFile("file")
		if fileErr != nil {
			writeError(w, http.StatusBadRequest, "nenhum arquivo enviado")
			return
		}
		defer file.Close()
		caption := r.FormValue("caption")
		msg, err = h.deps.WhatsApp.SendMedia(id, header.Filename, caption, userID, file)
	} else {
		var body struct {
			Text string `json:"text"`
		}
		if decodeErr := decodeJSON(r, &body); decodeErr != nil || body.Text == "" {
			writeError(w, http.StatusBadRequest, "texto é obrigatório")
			return
		}
		msg, err = h.deps.WhatsApp.SendText(id, body.Text, userID)
	}

	if err != nil {
		if errors.Is(err, whatsapp.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		var scErr *whatsapp.SidecarError
		if errors.As(err, &scErr) && scErr.Rejected() {
			status := http.StatusUnprocessableEntity
			if scErr.Status == http.StatusBadGateway || scErr.Status == http.StatusConflict {
				status = scErr.Status
			}
			writeError(w, status, scErr.Message)
			return
		}
		if errors.Is(err, whatsapp.ErrNotConnected) || errors.Is(err, whatsapp.ErrUnavailable) {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (h *Handler) handleWhatsAppConversationRead(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.deps.WhatsApp.MarkRead(id); err != nil {
		if errors.Is(err, whatsapp.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleWhatsAppConversationLinkPatient(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		PatientID string `json:"patientId"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	if err := h.deps.WhatsApp.LinkPatient(id, body.PatientID); err != nil {
		if errors.Is(err, whatsapp.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleWhatsAppMediaDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("messageId")
	msg, path, err := h.deps.WhatsApp.MediaFilePath(id)
	if err != nil {
		if errors.Is(err, whatsapp.ErrMessageNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeError(w, http.StatusNotFound, "mensagem não tem mídia")
		return
	}

	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "arquivo não encontrado no disco")
		return
	}
	defer f.Close()

	if msg.MediaMime != "" {
		w.Header().Set("Content-Type", msg.MediaMime)
	}
	name := msg.MediaOriginalName
	if name == "" {
		name = "arquivo"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, name))
	http.ServeContent(w, r, name, time.Time{}, f)
}

func (h *Handler) handleWhatsAppReminderSettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.deps.Settings.GetReminderSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *Handler) handleWhatsAppReminderSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var body settings.ReminderSettings
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	updated, err := h.deps.Settings.UpdateReminderSettings(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleWhatsAppBirthdaySettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.deps.Settings.GetBirthdaySettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *Handler) handleWhatsAppBirthdaySettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var body settings.BirthdaySettings
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	updated, err := h.deps.Settings.UpdateBirthdaySettings(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// handleWhatsAppWebhook recebe os eventos do sidecar (mensagem
// recebida/atualização de status/conexão). Não passa por requireAuth — o
// sidecar não tem cookie de sessão — então a validação aqui é: (a) a
// conexão precisa vir de loopback (o sidecar só fala com 127.0.0.1) e (b) um
// token compartilhado gerado em memória no startup do app, conhecido só
// pelo processo sidecar que o próprio app iniciou.
func (h *Handler) handleWhatsAppWebhook(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r.RemoteAddr) {
		writeError(w, http.StatusForbidden, "acesso negado")
		return
	}
	if r.Header.Get("X-Sidecar-Token") != h.deps.WhatsApp.WebhookToken() {
		writeError(w, http.StatusForbidden, "token inválido")
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if err := h.deps.WhatsApp.HandleWebhook(body); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
