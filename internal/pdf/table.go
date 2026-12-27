package pdf

import "github.com/go-pdf/fpdf"

const tableLineHeight = 5.5

// drawTable desenha uma tabela simples com cabeçalho repetido a cada quebra
// de página. Cada célula é truncada (com reticências) pela largura real do
// texto, já que o fpdf não quebra linha dentro de uma Cell de largura fixa —
// sem isso o texto de uma célula invade a célula vizinha.
func drawTable(pdf *fpdf.Fpdf, tr func(string) string, headers []string, widths []float64, rows [][]string) {
	if len(rows) == 0 {
		pdf.SetFont("Arial", "I", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(0, 6, tr("Nenhum registro."), "", 1, "L", false, 0, "")
		return
	}

	drawHeaderRow := func() {
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetFillColor(226, 232, 240)
		pdf.SetTextColor(15, 23, 42)
		for i, h := range headers {
			pdf.CellFormat(widths[i], tableLineHeight, tr(h), "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
	}

	pdf.SetDrawColor(203, 213, 225)
	pdf.SetLineWidth(0.1)
	drawHeaderRow()

	_, pageH := pdf.GetPageSize()
	_, _, _, bottom := pdf.GetMargins()

	fill := false
	for _, row := range rows {
		if pdf.GetY()+tableLineHeight > pageH-bottom {
			pdf.AddPage()
			drawHeaderRow()
		}
		pdf.SetFont("Arial", "", 8.5)
		pdf.SetTextColor(30, 41, 59)
		pdf.SetFillColor(248, 250, 252)
		for i, cell := range row {
			maxWidth := widths[i] - 2*pdf.GetCellMargin() - 0.5
			text := truncateToWidth(pdf, tr, cell, maxWidth)
			pdf.CellFormat(widths[i], tableLineHeight, text, "1", 0, "L", fill, 0, "")
		}
		pdf.Ln(-1)
		fill = !fill
	}
}

// truncateToWidth corta s (rodando o corte sobre o texto original em UTF-8,
// nunca sobre o resultado de tr — que já não é UTF-8 válido) adicionando
// reticências até caber em maxWidth unidades do documento. tr só é aplicado
// no candidato final medido/retornado, uma vez por tentativa.
func truncateToWidth(pdf *fpdf.Fpdf, tr func(string) string, s string, maxWidth float64) string {
	translated := tr(s)
	if maxWidth <= 0 || pdf.GetStringWidth(translated) <= maxWidth {
		return translated
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		candidate := tr(string(r) + "...")
		if pdf.GetStringWidth(candidate) <= maxWidth {
			return candidate
		}
	}
	return tr("...")
}

func orEmDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
