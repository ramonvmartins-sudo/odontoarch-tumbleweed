// Renderiza a lista de compras: produtos cuja quantidade atual já atingiu ou
// passou do estoque mínimo configurado, gerada sob demanda pelo operador.
package pdf

import (
	"fmt"
	"io"

	"github.com/go-pdf/fpdf"

	"odontoarch/internal/inventory"
)

type ShoppingListData struct {
	Products []inventory.Product
}

func RenderShoppingList(w io.Writer, data ShoppingListData) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(true, 16)
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")
	pdf.AddPage()

	pdf.SetFont("Arial", "B", 18)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 10, tr("Lista de Compras"), "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Gerado em: %s", nowBR())), "", 1, "L", false, 0, "")

	sectionTitle(pdf, tr, "Produtos abaixo do estoque mínimo")

	headers := []string{"Produto", "Estoque atual", "Mínimo", "Unidade"}
	widths := []float64{92, 34, 34, 26}

	rows := make([][]string, 0, len(data.Products))
	for _, p := range data.Products {
		rows = append(rows, []string{
			p.Name,
			fmt.Sprintf("%d", p.CurrentQuantity),
			fmt.Sprintf("%d", p.MinThreshold),
			p.Unit,
		})
	}
	drawTable(pdf, tr, headers, widths, rows)

	return pdf.Output(w)
}
