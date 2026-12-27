// Package pdf gera o PDF do prontuário completo de um paciente: dados
// cadastrais, o desenho do odontograma no estado atual, o histórico de
// evoluções, os tratamentos ortodônticos com suas visitas e a lista de
// documentos anexados.
package pdf

import (
	"fmt"
	"io"

	"github.com/go-pdf/fpdf"

	"odontoarch/internal/chart"
	"odontoarch/internal/documents"
	"odontoarch/internal/ortho"
	"odontoarch/internal/patients"
)

// DocumentOpener abre o conteúdo de um documento anexado para leitura. O
// pacote pdf não sabe onde os arquivos ficam armazenados em disco — quem
// gera o PDF (internal/httpapi) informa como abri-los, pra renderDocuments
// poder embutir a imagem/PDF de verdade em vez de só listar o nome.
type DocumentOpener func(documents.Document) (io.ReadCloser, error)

type ProntuarioData struct {
	Patient          patients.Patient
	ProfessionalName string
	ChartCurrent     []chart.ChartEntry
	ChartHistory     []chart.ChartEntry
	OrthoTreatments  []ortho.OrthoTreatment
	Documents        []documents.Document
	OpenDocument     DocumentOpener
	Letterhead       Letterhead
}

// RenderProntuario escreve o PDF do prontuário de data em w.
func RenderProntuario(w io.Writer, data ProntuarioData) error {
	pdf := newDocument("P", data.Letterhead)
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")

	renderHeader(pdf, tr, "Prontuário Odontológico", data.Patient, data.ProfessionalName)
	renderPatientInfo(pdf, tr, data.Patient)
	renderOdontogram(pdf, tr, data.ChartCurrent)
	renderChartHistory(pdf, tr, data.ChartHistory)
	renderOrtho(pdf, tr, data.OrthoTreatments)
	renderDocuments(pdf, tr, data.Documents, data.OpenDocument)

	return pdf.Output(w)
}

func sectionTitle(pdf *fpdf.Fpdf, tr func(string) string, title string) {
	pdf.Ln(3)
	pdf.SetFont("Arial", "B", 13)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 8, tr(title), "", 1, "L", false, 0, "")
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetLineWidth(0.2)
	y := pdf.GetY()
	left, _, right, _ := pdf.GetMargins()
	w, _ := pdf.GetPageSize()
	pdf.Line(left, y, w-right, y)
	pdf.Ln(2)
}

func renderHeader(pdf *fpdf.Fpdf, tr func(string) string, title string, p patients.Patient, professionalName string) {
	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, tr(title), "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Paciente: %s", p.Name)), "", 1, "L", false, 0, "")
	if professionalName != "" {
		pdf.CellFormat(0, 6, tr(fmt.Sprintf("Profissional responsável: %s", professionalName)), "", 1, "L", false, 0, "")
	}
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Gerado em: %s", nowBR())), "", 1, "L", false, 0, "")
}

func renderPatientInfo(pdf *fpdf.Fpdf, tr func(string) string, p patients.Patient) {
	sectionTitle(pdf, tr, "Dados do paciente")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(30, 41, 59)

	field := func(label, value string) {
		if value == "" {
			value = "—"
		}
		pdf.SetFont("Arial", "B", 10)
		pdf.CellFormat(38, 6, tr(label), "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 10)
		pdf.MultiCell(0, 6, tr(value), "", "L", false)
	}

	field("Nascimento:", formatDateOnlyBR(p.BirthDate))
	field("Telefone:", p.Phone)
	field("CPF:", p.CPF)
	field("Convênio:", insuranceLabel(p))
	field("Alergias:", p.Allergies)
	field("Alertas:", p.Alerts)
	field("Histórico médico:", p.MedicalHistory)
	field("Observações:", p.Notes)
}

func insuranceLabel(p patients.Patient) string {
	if p.InsuranceType == "convenio" {
		if p.InsuranceName != "" {
			return p.InsuranceName
		}
		return "Convênio"
	}
	return "Particular"
}
