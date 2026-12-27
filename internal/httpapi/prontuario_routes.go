package httpapi

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"

	"odontoarch/internal/documents"
	"odontoarch/internal/patients"
	"odontoarch/internal/pdf"
)

// handleProntuarioPDFOpen gera um link de uso único para o PDF do prontuário
// completo do paciente, para ser aberto no navegador padrão do sistema (ver
// pdf_tokens.go e pdf_view.go).
func (h *Handler) handleProntuarioPDFOpen(w http.ResponseWriter, r *http.Request) {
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
	token := h.pdfTokens.create(pdfTokenProntuario, patientID, professionalDisplayName(user))
	h.respondPDFLink(w, r, token)
}

// renderProntuarioPDF monta o PDF do prontuário completo do paciente —
// dados cadastrais, odontograma gráfico, histórico de evoluções, tratamentos
// ortodônticos com visitas e a lista de documentos — reaproveitando os
// mesmos serviços usados pelas rotas individuais de cada aba.
func (h *Handler) renderProntuarioPDF(patientID, professionalName string) ([]byte, error) {
	patient, err := h.deps.Patients.Get(patientID)
	if err != nil {
		return nil, err
	}

	chartCurrent, err := h.deps.Chart.CurrentStatus(patientID)
	if err != nil {
		return nil, err
	}
	chartHistory, err := h.deps.Chart.History(patientID)
	if err != nil {
		return nil, err
	}
	orthoTreatments, err := h.deps.Ortho.ListTreatments(patientID)
	if err != nil {
		return nil, err
	}
	docs, err := h.deps.Documents.List(patientID)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	err = pdf.RenderProntuario(&buf, pdf.ProntuarioData{
		Patient:          patient,
		ProfessionalName: professionalName,
		ChartCurrent:     chartCurrent,
		ChartHistory:     chartHistory,
		OrthoTreatments:  orthoTreatments,
		Documents:        docs,
		OpenDocument: func(d documents.Document) (io.ReadCloser, error) {
			return os.Open(h.deps.Documents.FullPath(d))
		},
		Letterhead: h.currentLetterhead(),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// handlePatientDocumentsPDFOpen gera um link de uso único para o PDF com a
// identificação do paciente e os documentos anexados a ele — versão
// enxuta do prontuário completo, pedida especificamente para a aba
// Documentos (sem odontograma/histórico/ortodontia).
func (h *Handler) handlePatientDocumentsPDFOpen(w http.ResponseWriter, r *http.Request) {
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
	token := h.pdfTokens.create(pdfTokenPatientDocuments, patientID, professionalDisplayName(user))
	h.respondPDFLink(w, r, token)
}

// renderPatientDocumentsPDF monta o PDF de identificação + documentos do
// paciente, reaproveitando o mesmo pdf.RenderPatientDocuments usado
// internamente pelo prontuário completo para a seção de documentos.
func (h *Handler) renderPatientDocumentsPDF(patientID, professionalName string) ([]byte, error) {
	patient, err := h.deps.Patients.Get(patientID)
	if err != nil {
		return nil, err
	}
	docs, err := h.deps.Documents.List(patientID)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	err = pdf.RenderPatientDocuments(&buf, pdf.PatientDocumentsData{
		Patient:          patient,
		ProfessionalName: professionalName,
		Documents:        docs,
		OpenDocument: func(d documents.Document) (io.ReadCloser, error) {
			return os.Open(h.deps.Documents.FullPath(d))
		},
		Letterhead: h.currentLetterhead(),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
