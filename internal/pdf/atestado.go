// Renderiza o PDF de atestado: comprovante de que o paciente esteve sob
// os cuidados do profissional num dia e horário determinados — receituário
// simples (retrato), com o texto padrão do consultório.
package pdf

import (
	"io"

	"odontoarch/internal/patients"
)

type AtestadoData struct {
	Patient          patients.Patient
	ProfessionalName string
	Specialty        string
	Title            string
	Address          string
	Phone            string
	Email            string
	Date             string // "YYYY-MM-DD"
	StartAt          string // "HH:MM"
	EndAt            string // "HH:MM"
	Letterhead       Letterhead
}

func RenderAtestado(w io.Writer, data AtestadoData) error {
	pdf, img, hasLogo := newDocumentWithLogo("P", data.Letterhead)
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")

	pageW, _ := pdf.GetPageSize()
	left, _, right, _ := pdf.GetMargins()
	headerBottom := renderClinicHeader(pdf, tr, img, hasLogo, SimpleDocHeader{
		Specialty: data.Specialty, ProfessionalName: data.ProfessionalName, Title: data.Title,
	}, left, pdf.GetY(), pageW-left-right, 36, 16, true)
	pdf.SetY(headerBottom + 8)

	pdf.SetFont("Arial", "B", 14)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, tr("Atestado"), "", 1, "C", false, 0, "")
	pdf.Ln(6)

	type segment struct {
		text string
		bold bool
	}
	segments := []segment{
		{"Atesto, para o fim de comprovação, que o(a) Sr.(a) ", false},
		{data.Patient.Name, true},
		{" esteve sob meus cuidados profissionais no dia ", false},
		{formatDateOnlyBR(data.Date), true},
		{" das ", false},
		{data.StartAt, true},
		{" às ", false},
		{data.EndAt, true},
		{" horas, para tratamento odontológico estando impossibilitado de exercer suas atividades profissionais neste horário.", false},
	}

	pdf.SetTextColor(30, 41, 59)
	const lineHeight = 7.0
	for _, seg := range segments {
		style := ""
		if seg.bold {
			style = "B"
		}
		pdf.SetFont("Arial", style, 12)
		pdf.Write(lineHeight, tr(seg.text))
	}
	pdf.Ln(lineHeight)

	renderSimpleFooter(pdf, tr, SimpleDocFooter{Address: data.Address, Phone: data.Phone, Email: data.Email})

	return pdf.Output(w)
}
