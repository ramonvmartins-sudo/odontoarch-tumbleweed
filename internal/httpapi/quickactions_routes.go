package httpapi

import (
	"errors"
	"net/http"

	"odontoarch/internal/quickactions"
)

func (h *Handler) handleQuickActionsList(w http.ResponseWriter, r *http.Request) {
	actions, err := h.deps.QuickActions.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, actions)
}

func (h *Handler) handleQuickActionCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProcedureID   string `json:"procedureId"`
		RequiresTooth bool   `json:"requiresTooth"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	created, err := h.deps.QuickActions.Create(body.ProcedureID, body.RequiresTooth)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleQuickActionDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.deps.QuickActions.Delete(id); err != nil {
		if errors.Is(err, quickactions.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
