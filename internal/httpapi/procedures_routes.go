package httpapi

import (
	"errors"
	"net/http"

	"odontoarch/internal/procedures"
)

func (h *Handler) handleProceduresList(w http.ResponseWriter, r *http.Request) {
	procs, err := h.deps.Procedures.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, procs)
}

func (h *Handler) handleProcedureCreate(w http.ResponseWriter, r *http.Request) {
	var p procedures.Procedure
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	created, err := h.deps.Procedures.Create(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleProcedureUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("procedureId")
	var p procedures.Procedure
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	updated, err := h.deps.Procedures.Update(id, p)
	if err != nil {
		if errors.Is(err, procedures.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleProcedureDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("procedureId")
	if err := h.deps.Procedures.Delete(id); err != nil {
		if errors.Is(err, procedures.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
