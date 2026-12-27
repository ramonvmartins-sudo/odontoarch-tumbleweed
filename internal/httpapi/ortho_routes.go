package httpapi

import (
	"errors"
	"net/http"
	"time"

	"odontoarch/internal/ortho"
)

func (h *Handler) handleOrthoTreatmentsList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	list, err := h.deps.Ortho.ListTreatments(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleOrthoTreatmentCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	var body ortho.OrthoTreatment
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	body.PatientID = patientID
	user := userFromContext(r)
	body.CreatedBy = user.ID
	body.UpdatedBy = user.ID
	created, err := h.deps.Ortho.CreateTreatment(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleOrthoTreatmentUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("treatmentId")
	var body ortho.OrthoTreatment
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	body.UpdatedBy = userFromContext(r).ID
	updated, err := h.deps.Ortho.UpdateTreatment(id, body)
	if err != nil {
		if errors.Is(err, ortho.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleOrthoTreatmentDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("treatmentId")
	if err := h.deps.Ortho.DeleteTreatment(id); err != nil {
		if errors.Is(err, ortho.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const orthoActivationRecallType = "Ativação Ortodôntica"

// handleOrthoVisitCreate registra a visita e, se o dentista informou em
// quantas semanas a próxima ativação deve ocorrer, já cria o recall
// correspondente — é essa composição que faz a ortodontia "avisar sozinha"
// quando o paciente precisa voltar, reaproveitando a tela de Recall que já
// existe em vez de duplicar um mecanismo de agendamento.
func (h *Handler) handleOrthoVisitCreate(w http.ResponseWriter, r *http.Request) {
	treatmentID := r.PathValue("treatmentId")
	var body ortho.OrthoVisit
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	userID := userFromContext(r).ID
	body.CreatedBy = userID
	visit, err := h.deps.Ortho.CreateVisit(treatmentID, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	response := struct {
		Visit  interface{} `json:"visit"`
		Recall interface{} `json:"recall"`
	}{Visit: visit}

	if visit.NextVisitWeeks != nil && *visit.NextVisitWeeks > 0 {
		recall, err := h.scheduleOrthoRecall(treatmentID, visit, userID)
		if err != nil {
			// A visita já foi salva; o recall é um extra — não falha a
			// requisição inteira se essa parte der erro.
			writeJSON(w, http.StatusCreated, response)
			return
		}
		response.Recall = recall
	}

	writeJSON(w, http.StatusCreated, response)
}

func (h *Handler) scheduleOrthoRecall(treatmentID string, visit ortho.OrthoVisit, userID string) (interface{}, error) {
	treatment, err := h.deps.Ortho.GetTreatment(treatmentID)
	if err != nil {
		return nil, err
	}

	types, err := h.deps.Recalls.ListTypes()
	if err != nil {
		return nil, err
	}
	recallTypeID := ""
	for _, t := range types {
		if t.Name == orthoActivationRecallType {
			recallTypeID = t.ID
			break
		}
	}
	if recallTypeID == "" {
		// intervalMonths não é usado por esse fluxo (a data é calculada
		// explicitamente abaixo a partir de next_visit_weeks) — só existe
		// porque CreateType exige um valor positivo.
		created, err := h.deps.Recalls.CreateType(orthoActivationRecallType, 1)
		if err != nil {
			return nil, err
		}
		recallTypeID = created.ID
	}

	visitDate, err := time.Parse("2006-01-02", visit.VisitDate)
	if err != nil {
		return nil, err
	}
	weeks := *visit.NextVisitWeeks
	dueDate := visitDate.AddDate(0, 0, 7*weeks).Format("2006-01-02")

	recall, err := h.deps.Recalls.Create(treatment.PatientID, recallTypeID, dueDate, userID)
	if err != nil {
		return nil, err
	}
	if err := h.deps.Ortho.SetVisitRecall(visit.ID, recall.ID); err != nil {
		return nil, err
	}
	return recall, nil
}

func (h *Handler) handleOrthoVisitDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("visitId")
	if err := h.deps.Ortho.DeleteVisit(id); err != nil {
		if errors.Is(err, ortho.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
