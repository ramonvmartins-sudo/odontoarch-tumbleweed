package httpapi

import (
	"bytes"
	"errors"
	"net/http"

	"odontoarch/internal/pdf"
	"odontoarch/internal/prescriptions"
)

func (h *Handler) handlePrescriptionsList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	list, err := h.deps.Prescriptions.ListByPatient(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handlePrescriptionCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	var body struct {
		Kind        string `json:"kind"`
		ModelKey    string `json:"modelKey"`
		FreeContent string `json:"freeContent"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	presc, err := h.deps.Prescriptions.Create(
		patientID, prescriptions.Kind(body.Kind), body.ModelKey, body.FreeContent, userFromContext(r).ID,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, presc)
}

// handlePrescriptionPDFOpen gera um link de uso único para o PDF do
// receituário já emitido — mesmo mecanismo de token/respondPDFLink das
// demais rotas de PDF, com o token carregando o ID do receituário (ver
// comentário em pdf_tokens.go).
func (h *Handler) handlePrescriptionPDFOpen(w http.ResponseWriter, r *http.Request) {
	prescID := r.PathValue("prescId")
	if _, err := h.deps.Prescriptions.Get(prescID); err != nil {
		if errors.Is(err, prescriptions.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	token := h.pdfTokens.create(pdfTokenReceituario, prescID, "")
	h.respondPDFLink(w, r, token)
}

// renderReceituarioPDF monta o PDF do receituário a partir do registro já
// persistido, do paciente e do perfil de quem o emitiu.
func (h *Handler) renderReceituarioPDF(prescID string) ([]byte, error) {
	presc, err := h.deps.Prescriptions.Get(prescID)
	if err != nil {
		return nil, err
	}
	patient, err := h.deps.Patients.Get(presc.PatientID)
	if err != nil {
		return nil, err
	}
	professional := issuingProfessional(h.deps.Auth, presc.IssuedBy)

	var buf bytes.Buffer
	err = pdf.RenderReceituario(&buf, pdf.ReceituarioData{
		Patient:          patient,
		ProfessionalName: professionalDisplayName(professional),
		Specialty:        professional.Specialty,
		Title:            professional.Title,
		CRO:              professional.CRO,
		Address:          professional.Address,
		Phone:            professional.Phone,
		Email:            professional.Email,
		Kind:             string(presc.Kind),
		Content:          presc.Content,
		Letterhead:       h.currentLetterhead(),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
