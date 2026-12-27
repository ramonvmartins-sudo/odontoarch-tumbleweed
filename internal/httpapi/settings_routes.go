package httpapi

import (
	"net/http"

	"odontoarch/internal/settings"
)

func (h *Handler) handleClinicHoursGet(w http.ResponseWriter, r *http.Request) {
	hours, err := h.deps.Settings.GetClinicHours()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, hours)
}

func (h *Handler) handleClinicHoursUpdate(w http.ResponseWriter, r *http.Request) {
	var body settings.ClinicHours
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	updated, err := h.deps.Settings.UpdateClinicHours(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
