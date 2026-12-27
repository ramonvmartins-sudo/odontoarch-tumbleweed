// Renderiza o PDF de um contrato/termo de consentimento já personalizado
// (texto com os placeholders do paciente já substituídos) — mesmo layout
// simples (retrato, cabeçalho/rodapé do profissional) do receituário de
// orientação em texto livre.
package pdf

import (
	"fmt"
	"io"

	"odontoarch/internal/patients"
)

type ContratoData struct {
	Patient          patients.Patient
	ProfessionalName string
	Specialty        string
	Title            string
	Address          string
	Phone            string
	Email            string
	ContractTitle    string
	Body             string
	Letterhead       Letterhead
}

func RenderContrato(w io.Writer, data ContratoData) error {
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
	pdf.CellFormat(0, 10, tr(data.ContractTitle), "", 1, "C", false, 0, "")
	pdf.Ln(2)

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Paciente: %s", data.Patient.Name)), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	pdf.SetFont("Arial", "", 12)
	pdf.SetTextColor(30, 41, 59)
	pdf.MultiCell(0, 7, tr(data.Body), "", "L", false)

	renderSimpleFooter(pdf, tr, SimpleDocFooter{Address: data.Address, Phone: data.Phone, Email: data.Email})

	return pdf.Output(w)
}
