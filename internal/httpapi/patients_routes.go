package httpapi

import (
	"errors"
	"net/http"

	"odontoarch/internal/patients"
)

func (h *Handler) handlePatientsList(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")
	list, err := h.deps.Patients.List(search)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handlePatientGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	patient, err := h.deps.Patients.Get(id)
	if err != nil {
		if errors.Is(err, patients.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, patient)
}

func (h *Handler) handlePatientCreate(w http.ResponseWriter, r *http.Request) {
	var p patients.Patient
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	user := userFromContext(r)
	p.CreatedBy = user.ID
	p.UpdatedBy = user.ID
	created, err := h.deps.Patients.Create(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handlePatientUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p patients.Patient
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	p.UpdatedBy = userFromContext(r).ID
	updated, err := h.deps.Patients.Update(id, p)
	if err != nil {
		if errors.Is(err, patients.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handlePatientDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.deps.Patients.Delete(id); err != nil {
		if errors.Is(err, patients.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
