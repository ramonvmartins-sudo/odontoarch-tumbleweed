package httpapi

import (
	"errors"
	"net/http"
	"time"

	"odontoarch/internal/ortho"
	"odontoarch/internal/recalls"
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

// handleOrthoVisitUpdate corrige uma visita já salva (errata) e mantém o
// retorno automático em Recall de acordo com a correção: se a data da
// visita ou as semanas mudaram, o retorno pendente muda de data; se as
// semanas foram apagadas, o retorno pendente é apagado; se antes não havia
// retorno e agora há semanas, ele é criado. Retorno já concluído não muda.
func (h *Handler) handleOrthoVisitUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("visitId")
	var body ortho.OrthoVisit
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	before, err := h.deps.Ortho.GetVisit(id)
	if err != nil {
		if errors.Is(err, ortho.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	userID := userFromContext(r).ID
	body.UpdatedBy = userID
	visit, err := h.deps.Ortho.UpdateVisit(id, body)
	if err != nil {
		if errors.Is(err, ortho.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	response := struct {
		Visit  interface{} `json:"visit"`
		Recall interface{} `json:"recall"`
	}{Visit: visit}

	// Como na criação, o recall é um extra: se essa parte falhar, a
	// correção da visita já está salva e a resposta não vira erro.
	if recall := h.syncOrthoRecall(before, visit, userID); recall != nil {
		response.Recall = recall
	}
	if refreshed, err := h.deps.Ortho.GetVisit(id); err == nil {
		response.Visit = refreshed
	}
	writeJSON(w, http.StatusOK, response)
}

// syncOrthoRecall devolve o recall com data nova (criado ou reagendado),
// ou nil se nada mudou de data.
func (h *Handler) syncOrthoRecall(before, visit ortho.OrthoVisit, userID string) interface{} {
	wantsRecall := visit.NextVisitWeeks != nil && *visit.NextVisitWeeks > 0

	if before.RecallID != "" {
		if !wantsRecall {
			if deleted, err := h.deps.Recalls.DeleteIfPending(before.RecallID); err == nil && deleted {
				_ = h.deps.Ortho.SetVisitRecall(visit.ID, "")
			}
			return nil
		}
		if before.VisitDate == visit.VisitDate && before.NextVisitWeeks != nil &&
			*before.NextVisitWeeks == *visit.NextVisitWeeks {
			return nil // a data do retorno não muda
		}
		visitDate, err := time.Parse("2006-01-02", visit.VisitDate)
		if err != nil {
			return nil
		}
		dueDate := visitDate.AddDate(0, 0, 7**visit.NextVisitWeeks).Format("2006-01-02")
		changed, err := h.deps.Recalls.RescheduleIfPending(before.RecallID, dueDate)
		if err == nil {
			if changed {
				return recalls.Recall{ID: before.RecallID, DueDate: dueDate}
			}
			return nil
		}
		if !errors.Is(err, recalls.ErrNotFound) {
			return nil
		}
		// O recall foi apagado na tela de Recall: cria um novo abaixo.
	}

	if !wantsRecall {
		return nil
	}
	recall, err := h.scheduleOrthoRecall(visit.OrthoTreatmentID, visit, userID)
	if err != nil {
		return nil
	}
	return recall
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
