package httpapi

import (
	"bytes"
	"errors"
	"net/http"

	"odontoarch/internal/patients"
	"odontoarch/internal/pdf"
)

// handleFaturaPDFOpen gera um link de uso único para o PDF de fatura do
// paciente — os procedimentos já realizados, os pagamentos e o saldo
// devedor — para abrir no navegador padrão do sistema (ver pdf_tokens.go e
// pdf_view.go).
func (h *Handler) handleFaturaPDFOpen(w http.ResponseWriter, r *http.Request) {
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
	token := h.pdfTokens.create(pdfTokenFatura, patientID, professionalDisplayName(user))
	h.respondPDFLink(w, r, token)
}

// renderFaturaPDF monta o PDF de fatura do paciente a partir dos
// procedimentos com status "concluido" e dos pagamentos já registrados.
func (h *Handler) renderFaturaPDF(patientID, professionalName string) ([]byte, error) {
	patient, err := h.deps.Patients.Get(patientID)
	if err != nil {
		return nil, err
	}
	plans, err := h.deps.Treatments.ListPlans(patientID)
	if err != nil {
		return nil, err
	}
	payments, err := h.deps.Billing.ListPayments(patientID)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	err = pdf.RenderFatura(&buf, pdf.FaturaData{
		Patient:          patient,
		ProfessionalName: professionalName,
		Plans:            plans,
		Payments:         payments,
		Letterhead:       h.currentLetterhead(),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
