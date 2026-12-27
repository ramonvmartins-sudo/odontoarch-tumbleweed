// Renderiza o PDF de orçamento: os planos de tratamento do paciente com o
// valor estimado de cada procedimento, pensado para o caso de um primeiro
// atendimento, quando o paciente ainda precisa aprovar os custos.
package pdf

import (
	"fmt"
	"io"

	"odontoarch/internal/patients"
	"odontoarch/internal/treatments"
)

type OrcamentoData struct {
	Patient          patients.Patient
	ProfessionalName string
	Plans            []treatments.TreatmentPlan
	Letterhead       Letterhead
}

func RenderOrcamento(w io.Writer, data OrcamentoData) error {
	pdf := newDocument("P", data.Letterhead)
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")

	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, tr("Orçamento Odontológico"), "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Paciente: %s", data.Patient.Name)), "", 1, "L", false, 0, "")
	if data.ProfessionalName != "" {
		pdf.CellFormat(0, 6, tr(fmt.Sprintf("Profissional responsável: %s", data.ProfessionalName)), "", 1, "L", false, 0, "")
	}
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Gerado em: %s", nowBR())), "", 1, "L", false, 0, "")
	for _, plan := range data.Plans {
		if plan.RetroactiveDate != "" {
			pdf.CellFormat(0, 6, tr(fmt.Sprintf("Orçamento original de: %s", formatDateOnlyBR(plan.RetroactiveDate))), "", 1, "L", false, 0, "")
			break
		}
	}

	sectionTitle(pdf, tr, "Procedimentos orçados")

	headers := []string{"Dente", "Descrição", "Status", "Valor estimado"}
	widths := []float64{18, 90, 34, 44}

	var total int64
	rows := make([][]string, 0)
	for _, plan := range data.Plans {
		for _, item := range plan.Items {
			tooth := "—"
			if item.ToothNumber != nil {
				tooth = fmt.Sprintf("%d", *item.ToothNumber)
			}
			rows = append(rows, []string{
				tooth,
				item.Description,
				orcamentoStatusLabels[item.Status],
				formatCentsBR(item.EstimatedCost),
			})
			total += item.EstimatedCost
		}
	}
	drawTable(pdf, tr, headers, widths, rows)

	pdf.Ln(3)
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 8, tr(fmt.Sprintf("Total estimado: %s", formatCentsBR(total))), "", 1, "R", false, 0, "")

	return pdf.Output(w)
}

var orcamentoStatusLabels = map[string]string{
	"planejado":    "Planejado",
	"em_andamento": "Em andamento",
	"concluido":    "Concluído",
}
