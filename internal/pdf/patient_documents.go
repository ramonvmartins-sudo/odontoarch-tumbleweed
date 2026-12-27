package pdf

import (
	"io"

	"odontoarch/internal/documents"
	"odontoarch/internal/patients"
)

// PatientDocumentsData é o conteúdo do PDF gerado a partir da aba
// Documentos do prontuário: só identificação do paciente + os documentos
// anexados (sem odontograma/histórico/ortodontia) — para quando o
// profissional só precisa exportar os exames/imagens de um paciente.
type PatientDocumentsData struct {
	Patient          patients.Patient
	ProfessionalName string
	Documents        []documents.Document
	OpenDocument     DocumentOpener
	Letterhead       Letterhead
}

// RenderPatientDocuments escreve em w um PDF com a identificação do
// paciente seguida dos documentos anexados a ele, reaproveitando os mesmos
// helpers de internal/pdf/prontuario.go e internal/pdf/sections.go usados
// no prontuário completo (inclusive a mesclagem de PDFs de verdade via
// gofpdi e o desenho de imagens).
func RenderPatientDocuments(w io.Writer, data PatientDocumentsData) error {
	pdf := newDocument("P", data.Letterhead)
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")

	renderHeader(pdf, tr, "Documentos do Paciente", data.Patient, data.ProfessionalName)
	renderPatientInfo(pdf, tr, data.Patient)
	renderDocuments(pdf, tr, data.Documents, data.OpenDocument)

	return pdf.Output(w)
}
