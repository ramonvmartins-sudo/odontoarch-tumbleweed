// Renderiza o PDF de receituário: orientações em texto livre (receituário
// simples, retrato) ou uma das prescrições fixas de antibiótico
// (receituário de controle especial, paisagem, duas vias na mesma folha).
package pdf

import (
	"fmt"
	"io"

	"github.com/go-pdf/fpdf"

	"odontoarch/internal/patients"
)

type ReceituarioData struct {
	Patient          patients.Patient
	ProfessionalName string
	Specialty        string
	Title            string
	CRO              string
	Address          string
	Phone            string
	Email            string
	Kind             string // "antibiotico" | "orientacao"
	Content          string
	Letterhead       Letterhead
}

func RenderReceituario(w io.Writer, data ReceituarioData) error {
	if data.Kind == "antibiotico" {
		return renderReceituarioControlado(w, data)
	}
	return renderReceituarioOrientacao(w, data)
}

// renderReceituarioOrientacao usa o mesmo layout de receituário simples do
// atestado (retrato, cabeçalho/rodapé com os dados do profissional).
func renderReceituarioOrientacao(w io.Writer, data ReceituarioData) error {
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
	pdf.CellFormat(0, 10, tr("Orientações"), "", 1, "C", false, 0, "")
	pdf.Ln(2)

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(fmt.Sprintf("Paciente: %s", data.Patient.Name)), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	pdf.SetFont("Arial", "", 12)
	pdf.SetTextColor(30, 41, 59)
	pdf.MultiCell(0, 7, tr(data.Content), "", "L", false)

	renderSimpleFooter(pdf, tr, SimpleDocFooter{Address: data.Address, Phone: data.Phone, Email: data.Email})

	return pdf.Output(w)
}

// renderReceituarioControlado monta o receituário de controle especial
// (antibióticos), paisagem, com duas vias idênticas lado a lado — pra
// imprimir as duas vias (farmácia/paciente) numa folha só. Cada via é um
// documento separado (uma fica na farmácia, outra com o paciente), então
// cada uma tem sua própria borda, sua própria logo e sua própria marca
// d'água — não uma só compartilhada pela folha inteira.
func renderReceituarioControlado(w io.Writer, data ReceituarioData) error {
	pdf := newDocument("L", Letterhead{}) // sem timbrado de página inteira: cada via desenha o seu, abaixo
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")

	pageW, pageH := pdf.GetPageSize()
	left, top, right, bottom := pdf.GetMargins()
	const colGap = 8.0
	colW := (pageW - left - right - colGap) / 2
	colH := pageH - top - bottom
	col1X := left
	col2X := left + colW + colGap

	var img letterheadImage
	hasLogo := false
	if data.Letterhead.LogoPath != "" {
		img, hasLogo = registerLetterheadLogo(pdf, data.Letterhead.LogoPath)
	}
	if hasLogo {
		// Marca d'água de cada via, contida na área daquela via só — a logo
		// nítida vai dentro da caixa de cabeçalho de cada uma (ver
		// renderReceituarioControladoVia), não solta no canto.
		drawWatermarkIn(pdf, img, col1X, top, colW, colH)
		drawWatermarkIn(pdf, img, col2X, top, colW, colH)
	}

	// Linha pontilhada indicando onde cortar entre as duas vias.
	pdf.SetDrawColor(148, 163, 184)
	pdf.SetLineWidth(0.3)
	pdf.SetDashPattern([]float64{2, 2}, 0)
	lineX := left + colW + colGap/2
	pdf.Line(lineX, top, lineX, pageH-bottom)
	pdf.SetDashPattern(nil, 0)

	renderReceituarioControladoVia(pdf, tr, data, img, hasLogo, col1X, top, colW, colH, "1ª via — Farmácia")
	renderReceituarioControladoVia(pdf, tr, data, img, hasLogo, col2X, top, colW, colH, "2ª via — Paciente")

	return pdf.Output(w)
}

// via é um pequeno acumulador de posição vertical dentro de uma coluna —
// necessário porque o cursor do fpdf não tem noção de "coluna": cada
// chamada de Cell/MultiCell precisa reposicionar X explicitamente (ver
// SetXY antes de cada linha), senão a próxima linha volta pra margem
// esquerda da página inteira.
type via struct {
	pdf *fpdf.Fpdf
	tr  func(string) string
	x   float64
	w   float64
	y   float64
}

func (v *via) line(h float64, style string, size float64, text string) {
	v.pdf.SetXY(v.x, v.y)
	v.pdf.SetFont("Arial", style, size)
	v.pdf.CellFormat(v.w, h, v.tr(text), "", 2, "L", false, 0, "")
	v.y = v.pdf.GetY()
}

func (v *via) wrapped(h float64, style string, size float64, text string) {
	v.pdf.SetXY(v.x, v.y)
	v.pdf.SetFont("Arial", style, size)
	v.pdf.MultiCell(v.w, h, v.tr(text), "", "L", false)
	v.y = v.pdf.GetY()
}

func (v *via) space(h float64) {
	v.y += h
}

// renderReceituarioControladoVia desenha uma via inteira dentro de
// [x,y,w,h]: borda ao redor de tudo (é um documento separado) e caixas de
// verdade em volta de "Identificação do emitente" e "Identificação do
// comprador/fornecedor", replicando o modelo de referência do consultório
// (referencias/modelo receituário controlado.png) — só "Paciente:",
// "Endereço:" e "Prescrição:" ficam soltos, sem caixa, como no modelo.
func renderReceituarioControladoVia(pdf *fpdf.Fpdf, tr func(string) string, data ReceituarioData, img letterheadImage, hasLogo bool, x, y, w, h float64, viaLabel string) {
	const (
		boxPad   = 3.0 // preenchimento interno das caixas
		innerPad = 6.0 // preenchimento entre a borda externa e o conteúdo
	)

	pdf.SetDrawColor(30, 41, 59)
	pdf.SetLineWidth(0.3)
	pdf.Rect(x, y, w, h, "D")

	innerX := x + innerPad
	innerW := w - 2*innerPad

	headerBottom := renderClinicHeader(pdf, tr, img, hasLogo, SimpleDocHeader{
		Specialty: data.Specialty, ProfessionalName: data.ProfessionalName, Title: data.Title,
	}, innerX, y+innerPad, innerW, 22, 6, false)

	v := &via{pdf: pdf, tr: tr, x: innerX, w: innerW, y: headerBottom + 5}

	pdf.SetTextColor(15, 23, 42)
	v.line(7, "B", 13, "RECEITUÁRIO DE CONTROLE ESPECIAL")
	pdf.SetTextColor(100, 116, 139)
	v.line(5, "", 9, viaLabel)
	v.space(3)

	// Caixa "Identificação do emitente".
	boxTopY := v.y
	box := &via{pdf: pdf, tr: tr, x: innerX + boxPad, w: innerW - 2*boxPad, y: boxTopY + boxPad}
	pdf.SetTextColor(30, 41, 59)
	box.line(6, "B", 10, "Identificação do emitente")
	box.line(6, "", 10, fmt.Sprintf("Nome completo: %s", data.ProfessionalName))
	box.line(6, "", 10, fmt.Sprintf("CRO: %s", orEmDash(data.CRO)))
	box.wrapped(6, "", 10, fmt.Sprintf("Endereço e telefone: %s", orEmDash(joinAddressPhone(data.Address, data.Phone))))
	boxBottomY := box.y + boxPad
	pdf.Rect(innerX, boxTopY, innerW, boxBottomY-boxTopY, "D")
	v.y = boxBottomY + 5

	v.line(6, "", 10, fmt.Sprintf("Paciente: %s", data.Patient.Name))
	v.line(6, "", 10, "Endereço: ___________________________________")
	v.space(3)

	v.line(6, "B", 10, "Prescrição:")
	v.wrapped(6, "", 11, data.Content)
	v.space(6)

	// Caixas "Identificação do comprador" / "Identificação do fornecedor",
	// lado a lado, mesma altura (a maior das duas).
	rowTopY := v.y
	const halfGap = 4.0
	halfW := (innerW - halfGap) / 2
	compradorX := innerX
	fornecedorX := innerX + halfW + halfGap

	pdf.SetTextColor(100, 116, 139)
	compBox := &via{pdf: pdf, tr: tr, x: compradorX + boxPad, w: halfW - 2*boxPad, y: rowTopY + boxPad}
	compBox.line(5, "B", 9, "Identificação do comprador")
	compBox.line(5, "", 9, "Nome: ______________________")
	compBox.line(5, "", 9, "Ident.: _____________")
	compBox.line(5, "", 9, "Órgão emissor: _____________")
	compBox.line(5, "", 9, "Endereço: ______________________")
	compBox.line(5, "", 9, "Cidade/UF: _____________")
	compBox.line(5, "", 9, "Telefone: _____________")

	fornBox := &via{pdf: pdf, tr: tr, x: fornecedorX + boxPad, w: halfW - 2*boxPad, y: rowTopY + boxPad}
	fornBox.line(5, "B", 9, "Identificação do fornecedor")
	fornBox.space(8)
	fornBox.line(5, "", 9, "Assinatura do farmacêutico:")
	fornBox.space(6)
	fornBox.line(5, "", 9, "Data: ___/___/___")

	rowBottomY := compBox.y
	if fornBox.y > rowBottomY {
		rowBottomY = fornBox.y
	}
	rowBottomY += boxPad

	pdf.Rect(compradorX, rowTopY, halfW, rowBottomY-rowTopY, "D")
	pdf.Rect(fornecedorX, rowTopY, halfW, rowBottomY-rowTopY, "D")
}

func joinAddressPhone(address, phone string) string {
	if address == "" {
		return phone
	}
	if phone == "" {
		return address
	}
	return address + " — " + phone
}
