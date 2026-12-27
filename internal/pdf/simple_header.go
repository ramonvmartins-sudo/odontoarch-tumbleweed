package pdf

import (
	"github.com/go-pdf/fpdf"
)

// SimpleDocHeader são os dados do profissional exibidos no cabeçalho de
// Atestado/Receituário (ver renderHeader) — Especialidade / Nome completo /
// Título, alinhados à esquerda ao lado da logo.
type SimpleDocHeader struct {
	Specialty        string
	ProfessionalName string
	Title            string
}

// SimpleDocFooter é o rodapé do "receituário simples" — Endereço / Contato
// / Email, centralizados, fixado perto do final da página.
type SimpleDocFooter struct {
	Address string
	Phone   string
	Email   string
}

const headerLogoMaxW = 70.0 // teto pra logo muito "larga" não engolir a linha toda

// renderClinicHeader desenha o cabeçalho do consultório — pedido
// explicitamente pelo cliente nessa posição, no topo do documento: a logo
// (quando configurada) à esquerda e Especialidade/Nome completo/Título à
// direita, sem caixa/borda ao redor. Usado por Atestado, Receituário
// simples e cada via do Receituário controlado.
//   - logoTargetH controla o tamanho da logo (maior nos documentos de
//     página inteira, menor por via no controlado, que tem menos espaço
//     vertical disponível).
//   - textGap é o espaço horizontal entre a logo e o texto.
//   - centerText, quando true, centraliza o bloco de texto verticalmente
//     em relação à altura da logo (visual mais equilibrado no receituário
//     simples); quando false, alinha o texto pelo topo, junto com a logo
//     (usado no receituário controlado, que já está com o visual aprovado).
//
// Devolve o Y logo abaixo do cabeçalho, pronto pro resto do conteúdo
// continuar.
func renderClinicHeader(pdf *fpdf.Fpdf, tr func(string) string, img letterheadImage, hasLogo bool, h SimpleDocHeader, x, y, w, logoTargetH, textGap float64, centerText bool) float64 {
	textX := x
	bottom := y
	logoH := 0.0

	if hasLogo {
		logoW := logoTargetH * img.naturalW / img.naturalH
		logoH = logoTargetH
		if logoW > headerLogoMaxW {
			logoW = headerLogoMaxW
			logoH = headerLogoMaxW * img.naturalH / img.naturalW
		}
		pdf.ImageOptions("clinic-logo", x, y, logoW, logoH, false, img.opts, 0, "")
		textX = x + logoW + textGap
		bottom = y + logoH
	}

	const (
		specialtyH = 6.0
		nameH      = 5.0
		titleH     = 5.0
	)
	textBlockH := 0.0
	if h.Specialty != "" {
		textBlockH += specialtyH
	}
	if h.ProfessionalName != "" {
		textBlockH += nameH
	}
	if h.Title != "" {
		textBlockH += titleH
	}

	ty := y
	if centerText && hasLogo && logoH > textBlockH {
		ty = y + (logoH-textBlockH)/2
	}

	textW := w - (textX - x)
	pdf.SetTextColor(15, 23, 42)
	if h.Specialty != "" {
		pdf.SetXY(textX, ty)
		pdf.SetFont("Arial", "BI", 13)
		pdf.CellFormat(textW, specialtyH, tr(h.Specialty), "", 2, "L", false, 0, "")
		ty = pdf.GetY()
	}
	if h.ProfessionalName != "" {
		pdf.SetXY(textX, ty)
		pdf.SetFont("Arial", "BI", 10)
		pdf.CellFormat(textW, nameH, tr(h.ProfessionalName), "", 2, "L", false, 0, "")
		ty = pdf.GetY()
	}
	if h.Title != "" {
		pdf.SetXY(textX, ty)
		pdf.SetFont("Arial", "BI", 10)
		pdf.CellFormat(textW, titleH, tr(h.Title), "", 2, "L", false, 0, "")
		ty = pdf.GetY()
	}
	if ty > bottom {
		bottom = ty
	}

	return bottom
}

// renderSimpleFooter fixa o rodapé perto do final da página atual —
// chamado depois do corpo do documento, então funciona bem tanto pra
// atestados curtos quanto orientações longas.
func renderSimpleFooter(pdf *fpdf.Fpdf, tr func(string) string, f SimpleDocFooter) {
	_, pageH := pdf.GetPageSize()
	_, _, _, bottom := pdf.GetMargins()
	pdf.SetY(pageH - bottom - 20)

	pdf.SetFont("Arial", "I", 9)
	pdf.SetTextColor(100, 116, 139)
	if f.Address != "" {
		pdf.CellFormat(0, 5, tr(f.Address), "", 1, "C", false, 0, "")
	}
	if f.Phone != "" {
		pdf.CellFormat(0, 5, tr("Contato: "+f.Phone), "", 1, "C", false, 0, "")
	}
	if f.Email != "" {
		pdf.CellFormat(0, 5, tr("Email: "+f.Email), "", 1, "C", false, 0, "")
	}
}
