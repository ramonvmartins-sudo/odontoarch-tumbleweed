package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"odontoarch/internal/calendarsync"
	"odontoarch/internal/settings"
)

// caldavSettingsResponse nunca ecoa a senha de volta ao frontend — só
// indica se uma já está gravada, para a tela decidir se mostra o campo
// vazio ("nunca configurada") ou com um placeholder ("já tem uma senha").
type caldavSettingsResponse struct {
	Enabled     bool   `json:"enabled"`
	BaseURL     string `json:"baseUrl"`
	Username    string `json:"username"`
	HasPassword bool   `json:"hasPassword"`
}

func (h *Handler) handleCalDAVSettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.deps.Settings.GetCalDAVSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, caldavSettingsResponse{
		Enabled: cfg.Enabled, BaseURL: cfg.BaseURL, Username: cfg.Username, HasPassword: cfg.Password != "",
	})
}

func (h *Handler) handleCalDAVSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var body settings.CalDAVSettings
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	updated, err := h.deps.Settings.UpdateCalDAVSettings(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if updated.Enabled {
		// Síncrono e com timeout curto de propósito: dá pra ver na hora se
		// o servidor CalDAV informado é alcançável, em vez de descobrir só
		// no próximo ciclo do sincronizador em background. Roda sempre que
		// salvar habilitado — inclusive se já estava habilitado antes —
		// para que corrigir uma URL/senha errada e salvar de novo realmente
		// tente reconectar (ver comentário em UpdateCalDAVSettings).
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		if _, err := h.deps.CalendarSync.EnableAndSync(ctx); err != nil {
			writeError(w, http.StatusBadGateway, "CalDAV salvo, mas a conexão falhou: "+err.Error())
			return
		}
	}

	writeJSON(w, http.StatusOK, caldavSettingsResponse{
		Enabled: updated.Enabled, BaseURL: updated.BaseURL, Username: updated.Username, HasPassword: updated.Password != "",
	})
}

func (h *Handler) handleCalDAVSyncNow(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := h.deps.CalendarSync.SyncAll(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleCalDAVPendingList(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "parâmetros 'from' e 'to' são obrigatórios")
		return
	}
	list, err := h.deps.CalendarSync.ListPending(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleCalDAVPendingLink(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		PatientID string `json:"patientId"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	appt, err := h.deps.CalendarSync.LinkPending(body.PatientID, id)
	if err != nil {
		if errors.Is(err, calendarsync.ErrPendingNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, appt)
}

func (h *Handler) handleCalDAVPendingDiscard(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := h.deps.CalendarSync.DiscardPending(ctx, id); err != nil {
		if errors.Is(err, calendarsync.ErrPendingNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		log.Printf("caldav: erro ao descartar pendente %s: %v", id, err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
