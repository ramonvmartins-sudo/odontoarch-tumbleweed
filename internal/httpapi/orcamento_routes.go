package httpapi

import (
	"bytes"
	"errors"
	"net/http"

	"odontoarch/internal/patients"
	"odontoarch/internal/pdf"
)

// handleOrcamentoPDFOpen gera um link de uso único para o PDF de orçamento
// do paciente — os planos de tratamento com seus valores estimados — para
// abrir no navegador padrão do sistema (ver pdf_tokens.go e pdf_view.go).
func (h *Handler) handleOrcamentoPDFOpen(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	if _, err := h.deps.Patients.Get(patientID); err != nil {
		if errors.Is(err, patients.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	user := userFromContext(r)
	token := h.pdfTokens.create(pdfTokenOrcamento, patientID, professionalDisplayName(user))
	h.respondPDFLink(w, r, token)
}

// renderOrcamentoPDF monta o PDF de orçamento do paciente a partir dos
// planos de tratamento já cadastrados (aba Financeiro).
func (h *Handler) renderOrcamentoPDF(patientID, professionalName string) ([]byte, error) {
	patient, err := h.deps.Patients.Get(patientID)
	if err != nil {
		return nil, err
	}
	plans, err := h.deps.Treatments.ListPlans(patientID)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	err = pdf.RenderOrcamento(&buf, pdf.OrcamentoData{
		Patient:          patient,
		ProfessionalName: professionalName,
		Plans:            plans,
		Letterhead:       h.currentLetterhead(),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
