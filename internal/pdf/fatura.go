// Renderiza o PDF de fatura: os procedimentos já realizados (não os
// planejados) e os pagamentos já registrados, com o saldo devedor — pronta
// para cobrança, diferente do orçamento, que lista tudo, independente do
// status.
package pdf

import (
	"fmt"
	"io"

	"odontoarch/internal/billing"
	"odontoarch/internal/patients"
	"odontoarch/internal/treatments"
)

type FaturaData struct {
	Patient          patients.Patient
	ProfessionalName string
	Plans            []treatments.TreatmentPlan
	Payments         []billing.Payment
	Letterhead       Letterhead
}

func RenderFatura(w io.Writer, data FaturaData) error {
	pdf := newDocument("P", data.Letterhead)
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")

	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, tr("Fatura Odontológica"), "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Paciente: %s", data.Patient.Name)), "", 1, "L", false, 0, "")
	if data.ProfessionalName != "" {
		pdf.CellFormat(0, 6, tr(fmt.Sprintf("Profissional responsável: %s", data.ProfessionalName)), "", 1, "L", false, 0, "")
	}
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Gerado em: %s", nowBR())), "", 1, "L", false, 0, "")

	sectionTitle(pdf, tr, "Procedimentos realizados")

	procHeaders := []string{"Dente", "Descrição", "Valor"}
	procWidths := []float64{18, 116, 48}

	var totalRealizado int64
	procRows := make([][]string, 0)
	for _, plan := range data.Plans {
		for _, item := range plan.Items {
			if item.Status != "concluido" {
				continue
			}
			tooth := "—"
			if item.ToothNumber != nil {
				tooth = fmt.Sprintf("%d", *item.ToothNumber)
			}
			procRows = append(procRows, []string{tooth, item.Description, formatCentsBR(item.EstimatedCost)})
			totalRealizado += item.EstimatedCost
		}
	}
	drawTable(pdf, tr, procHeaders, procWidths, procRows)

	pdf.Ln(2)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 7, tr(fmt.Sprintf("Total realizado: %s", formatCentsBR(totalRealizado))), "", 1, "R", false, 0, "")

	sectionTitle(pdf, tr, "Pagamentos")

	paymentHeaders := []string{"Data", "Valor", "Método", "Nota"}
	paymentWidths := []float64{26, 34, 40, 82}

	var totalPago int64
	paymentRows := make([][]string, 0, len(data.Payments))
	for _, p := range data.Payments {
		paymentRows = append(paymentRows, []string{
			formatDateOnlyBR(p.PaidAt),
			formatCentsBR(p.Amount),
			orEmDash(p.Method),
			orEmDash(p.Note),
		})
		totalPago += p.Amount
	}
	drawTable(pdf, tr, paymentHeaders, paymentWidths, paymentRows)

	pdf.Ln(2)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 7, tr(fmt.Sprintf("Total pago: %s", formatCentsBR(totalPago))), "", 1, "R", false, 0, "")

	saldo := totalRealizado - totalPago
	pdf.Ln(3)
	pdf.SetFont("Arial", "B", 13)
	if saldo > 0 {
		pdf.SetTextColor(185, 28, 28)
		pdf.CellFormat(0, 8, tr(fmt.Sprintf("Saldo devedor: %s", formatCentsBR(saldo))), "", 1, "R", false, 0, "")
	} else {
		pdf.SetTextColor(21, 128, 61)
		pdf.CellFormat(0, 8, tr("Fatura quitada"), "", 1, "R", false, 0, "")
	}

	return pdf.Output(w)
}
