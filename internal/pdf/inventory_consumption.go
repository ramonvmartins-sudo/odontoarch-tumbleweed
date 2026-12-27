// Renderiza o relatório semanal de consumo de estoque: quanto foi deduzido
// de cada produto (por procedimentos concluídos) num intervalo de datas.
package pdf

import (
	"fmt"
	"io"

	"github.com/go-pdf/fpdf"

	"odontoarch/internal/inventory"
)

type InventoryConsumptionData struct {
	From string // "2006-01-02"
	To   string // "2006-01-02"
	Rows []inventory.ConsumptionRow
}

func RenderInventoryConsumption(w io.Writer, data InventoryConsumptionData) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(true, 16)
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")
	pdf.AddPage()

	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, tr("Consumo de Estoque"), "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Período: %s a %s", formatDateOnlyBR(data.From), formatDateOnlyBR(data.To))), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Gerado em: %s", nowBR())), "", 1, "L", false, 0, "")

	sectionTitle(pdf, tr, "Produtos consumidos no período")

	headers := []string{"Produto", "Quantidade consumida", "Unidade"}
	widths := []float64{110, 46, 30}

	rows := make([][]string, 0, len(data.Rows))
	for _, r := range data.Rows {
		rows = append(rows, []string{r.ProductName, fmt.Sprintf("%d", r.Quantity), r.Unit})
	}
	drawTable(pdf, tr, headers, widths, rows)

	return pdf.Output(w)
}
