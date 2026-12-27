package httpapi

import (
	"errors"
	"net/http"

	"odontoarch/internal/implants"
)

type implantPointsResponse struct {
	Current []implants.Entry `json:"current"`
	History []implants.Entry `json:"history"`
}

func (h *Handler) handleImplantPointsGet(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	current, err := h.deps.Implants.CurrentStatus(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	history, err := h.deps.Implants.History(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, implantPointsResponse{Current: current, History: history})
}

// handleImplantPointsBatchCreate salva uma ou mais marcações de ponto de
// mini-implante de uma vez, todas com o mesmo GroupID — usado pelo botão
// "Salvar intervenções" do odontograma junto com o lote de chart_entries.
func (h *Handler) handleImplantPointsBatchCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	var body struct {
		Entries []implants.Entry `json:"entries"`
		GroupID string           `json:"groupId"`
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

	created, err := h.deps.Implants.CreateBatch(body.Entries, body.GroupID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// handleImplantPointDelete remove um único registro do histórico de
// mini-implante — usado pra desfazer uma marcação (ex: "planejado") direto
// no histórico, quando não há item de orçamento vinculado a ela (nesse caso
// excluir o item de orçamento já reverte automaticamente, ver
// handleTreatmentItemDelete/revertPlannedMarking em treatments_routes.go).
func (h *Handler) handleImplantPointDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("entryId")
	if err := h.deps.Implants.Delete(id); err != nil {
		if errors.Is(err, implants.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
