package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"odontoarch/internal/remotedocs"
	"odontoarch/internal/updater"
)

// --- atualização automática ---

func (h *Handler) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.deps.Updater.Status())
}

func (h *Handler) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	// A compilação pode levar minutos: roda em segundo plano e o frontend
	// acompanha por GET /api/update/status.
	go func() {
		if err := h.deps.Updater.CheckAndUpdate(context.Background()); err != nil && !errors.Is(err, updater.ErrBusy) {
			log.Printf("atualização (manual): %v", err)
		}
	}()
	time.Sleep(300 * time.Millisecond)
	writeJSON(w, http.StatusAccepted, h.deps.Updater.Status())
}

func (h *Handler) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AutoEnabled bool `json:"autoEnabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if err := h.deps.Updater.SetAutoEnabled(body.AutoEnabled); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, h.deps.Updater.Status())
}

// --- upload remoto de documentos ---

func (h *Handler) handleRemoteDocsSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.deps.RemoteDocs.GetSettings())
}

func (h *Handler) handleRemoteDocsSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var in remotedocs.SettingsInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	out, err := h.deps.RemoteDocs.UpdateSettings(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleRemoteDocsState(w http.ResponseWriter, r *http.Request) {
	st, err := h.deps.RemoteDocs.State()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) handleRemoteDocsSync(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	_ = h.deps.RemoteDocs.Sync(ctx) // o erro fica em State().LastError
	h.handleRemoteDocsState(w, r)
}

func (h *Handler) handleRemoteDocsConfirm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RemoteIDs []string `json:"remoteIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.RemoteIDs) == 0 {
		writeError(w, http.StatusBadRequest, "nenhum documento informado")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	writeJSON(w, http.StatusOK, h.deps.RemoteDocs.Confirm(ctx, body.RemoteIDs))
}

// --- biblioteca do WhatsApp (Baileys), botão em Configurações > WhatsApp ---

func (h *Handler) handleWhatsAppLibStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.deps.Updater.LibStatus())
}

func (h *Handler) handleWhatsAppLibUpdate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Updater.StartLibUpdate(); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, updater.ErrBusy) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, h.deps.Updater.LibStatus())
}

func (h *Handler) handleWhatsAppLibRollback(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Updater.StartLibRollback(); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, updater.ErrBusy) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, h.deps.Updater.LibStatus())
}
