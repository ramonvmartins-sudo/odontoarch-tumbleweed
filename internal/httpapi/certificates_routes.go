package httpapi

import (
	"bytes"
	"errors"
	"net/http"

	"odontoarch/internal/certificates"
	"odontoarch/internal/pdf"
)

func (h *Handler) handleCertificatesList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	list, err := h.deps.Certificates.ListByPatient(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleCertificateCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	var body struct {
		Date    string `json:"date"`
		StartAt string `json:"startAt"`
		EndAt   string `json:"endAt"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	cert, err := h.deps.Certificates.Create(patientID, body.Date, body.StartAt, body.EndAt, userFromContext(r).ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, cert)
}

// handleCertificatePDFOpen gera um link de uso único para o PDF do
// atestado já emitido (ver handleCertificateCreate) — mesmo mecanismo de
// token/respondPDFLink das demais rotas de PDF, só que aqui o token carrega
// o ID do atestado, não o do paciente (ver comentário em pdf_tokens.go).
func (h *Handler) handleCertificatePDFOpen(w http.ResponseWriter, r *http.Request) {
	certID := r.PathValue("certId")
	if _, err := h.deps.Certificates.Get(certID); err != nil {
		if errors.Is(err, certificates.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	token := h.pdfTokens.create(pdfTokenAtestado, certID, "")
	h.respondPDFLink(w, r, token)
}

// renderAtestadoPDF monta o PDF do atestado a partir do registro já
// persistido, do paciente e do perfil de quem o emitiu.
func (h *Handler) renderAtestadoPDF(certID string) ([]byte, error) {
	cert, err := h.deps.Certificates.Get(certID)
	if err != nil {
		return nil, err
	}
	patient, err := h.deps.Patients.Get(cert.PatientID)
	if err != nil {
		return nil, err
	}
	professional := issuingProfessional(h.deps.Auth, cert.IssuedBy)

	var buf bytes.Buffer
	err = pdf.RenderAtestado(&buf, pdf.AtestadoData{
		Patient:          patient,
		ProfessionalName: professionalDisplayName(professional),
		Specialty:        professional.Specialty,
		Title:            professional.Title,
		Address:          professional.Address,
		Phone:            professional.Phone,
		Email:            professional.Email,
		Date:             cert.Date,
		StartAt:          cert.StartAt,
		EndAt:            cert.EndAt,
		Letterhead:       h.currentLetterhead(),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
