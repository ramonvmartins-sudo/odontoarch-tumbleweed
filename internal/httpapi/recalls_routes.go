package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"odontoarch/internal/recalls"
)

func (h *Handler) handleRecallTypesList(w http.ResponseWriter, r *http.Request) {
	types, err := h.deps.Recalls.ListTypes()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, types)
}

func (h *Handler) handleRecallTypeCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name           string `json:"name"`
		IntervalMonths int    `json:"intervalMonths"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	t, err := h.deps.Recalls.CreateType(body.Name, body.IntervalMonths)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) handleRecallTypeDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("typeId")
	if err := h.deps.Recalls.DeleteType(id); err != nil {
		if errors.Is(err, recalls.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handlePatientRecallsList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	list, err := h.deps.Recalls.ListByPatient(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handlePatientRecallCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	var body struct {
		RecallTypeID string `json:"recallTypeId"`
		DueDate      string `json:"dueDate"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	created, err := h.deps.Recalls.Create(patientID, body.RecallTypeID, body.DueDate, userFromContext(r).ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleRecallsDue(w http.ResponseWriter, r *http.Request) {
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			days = parsed
		}
	}
	list, err := h.deps.Recalls.ListDue(days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleRecallMarkDone(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("recallId")
	next, err := h.deps.Recalls.MarkDone(id, userFromContext(r).ID)
	if err != nil {
		if errors.Is(err, recalls.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, next)
}

func (h *Handler) handleRecallDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("recallId")
	if err := h.deps.Recalls.Delete(id); err != nil {
		if errors.Is(err, recalls.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
