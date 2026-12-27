package httpapi

import (
	"errors"
	"net/http"

	"odontoarch/internal/chart"
)

type chartResponse struct {
	Current []chart.ChartEntry `json:"current"`
	History []chart.ChartEntry `json:"history"`
}

func (h *Handler) handleChartGet(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	current, err := h.deps.Chart.CurrentStatus(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	history, err := h.deps.Chart.History(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, chartResponse{Current: current, History: history})
}

func (h *Handler) handleChartCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	var e chart.ChartEntry
	if err := decodeJSON(r, &e); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	e.PatientID = patientID
	e.CreatedBy = userFromContext(r).ID

	created, err := h.deps.Chart.Create(e)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// handleChartBatchCreate salva várias entradas de uma vez, todas como uma
// única evolução (mesmo GroupID) — usado pelo botão "Salvar intervenções"
// do odontograma, que acumula alterações localmente antes de persistir.
func (h *Handler) handleChartBatchCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	var body struct {
		Entries []chart.ChartEntry `json:"entries"`
		GroupID string             `json:"groupId"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	userID := userFromContext(r).ID
	for i := range body.Entries {
		body.Entries[i].PatientID = patientID
		body.Entries[i].CreatedBy = userID
	}

	created, err := h.deps.Chart.CreateBatch(body.Entries, body.GroupID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleChartEntryDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("entryId")
	if err := h.deps.Chart.Delete(id); err != nil {
		if errors.Is(err, chart.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
