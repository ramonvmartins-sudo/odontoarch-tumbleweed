package httpapi

import (
	"bytes"
	"errors"
	"net/http"

	"odontoarch/internal/contracts"
	"odontoarch/internal/pdf"
)

func (h *Handler) handleDocumentTemplatesList(w http.ResponseWriter, r *http.Request) {
	templates, err := h.deps.ContractTemplates.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, templates)
}

func (h *Handler) handleDocumentTemplateCreate(w http.ResponseWriter, r *http.Request) {
	var t contracts.Template
	if err := decodeJSON(r, &t); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	created, err := h.deps.ContractTemplates.Create(t)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleDocumentTemplateUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("templateId")
	var t contracts.Template
	if err := decodeJSON(r, &t); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	updated, err := h.deps.ContractTemplates.Update(id, t)
	if err != nil {
		if errors.Is(err, contracts.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleDocumentTemplateDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("templateId")
	if err := h.deps.ContractTemplates.Delete(id); err != nil {
		if errors.Is(err, contracts.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handlePatientContractsList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	list, err := h.deps.ContractInstances.ListByPatient(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handlePatientContractCreate gera um novo contrato/termo para o paciente a
// partir de um modelo — o texto já sai personalizado com os dados dele (ver
// contracts.InstanceService.Create) e é gravado como snapshot imutável.
func (h *Handler) handlePatientContractCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	var body struct {
		TemplateID string `json:"templateId"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	patient, err := h.deps.Patients.Get(patientID)
	if err != nil {
		writeError(w, http.StatusNotFound, "paciente não encontrado")
		return
	}
	created, err := h.deps.ContractInstances.Create(patientID, body.TemplateID, patient, userFromContext(r).ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// handleContractPDFOpen gera um link de uso único para o PDF do contrato já
// emitido — mesmo mecanismo de token/respondPDFLink das demais rotas de PDF.
func (h *Handler) handleContractPDFOpen(w http.ResponseWriter, r *http.Request) {
	contractID := r.PathValue("contractId")
	if _, err := h.deps.ContractInstances.Get(contractID); err != nil {
		if errors.Is(err, contracts.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	token := h.pdfTokens.create(pdfTokenContrato, contractID, "")
	h.respondPDFLink(w, r, token)
}

// renderContratoPDF monta o PDF do contrato a partir do registro já
// persistido (snapshot do texto), do paciente e do perfil de quem o gerou.
func (h *Handler) renderContratoPDF(contractID string) ([]byte, error) {
	inst, err := h.deps.ContractInstances.Get(contractID)
	if err != nil {
		return nil, err
	}
	patient, err := h.deps.Patients.Get(inst.PatientID)
	if err != nil {
		return nil, err
	}
	professional := issuingProfessional(h.deps.Auth, inst.CreatedBy)

	var buf bytes.Buffer
	err = pdf.RenderContrato(&buf, pdf.ContratoData{
		Patient:          patient,
		ProfessionalName: professionalDisplayName(professional),
		Specialty:        professional.Specialty,
		Title:            professional.Title,
		Address:          professional.Address,
		Phone:            professional.Phone,
		Email:            professional.Email,
		ContractTitle:    inst.Title,
		Body:             inst.RenderedBody,
		Letterhead:       h.currentLetterhead(),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
