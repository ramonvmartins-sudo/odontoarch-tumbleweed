package pdf

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/go-pdf/fpdf"
)

// Letterhead é o papel timbrado aplicado a um documento: a logomarca da
// clínica, nítida no canto superior esquerdo, e a mesma imagem no maior
// tamanho possível sem distorcer a proporção, como marca d'água clara de
// fundo, sem atrapalhar a leitura do texto. LogoPath vazio = sem papel
// timbrado, sem nenhum efeito (comportamento de antes desta feature,
// preservado).
type Letterhead struct {
	LogoPath string
}

const (
	letterheadAlpha      = 0.08
	letterheadCornerPad  = 4.0
	letterheadCornerMaxW = 55.0
	letterheadCornerMaxH = 30.0
	letterheadTopMargin  = 42.0 // reserva espaço pra logo não colidir com o título do documento
	defaultTopMargin     = 12.0
)

// letterheadImage é a logomarca já registrada no documento — devolvida por
// registerLetterheadLogo pra poder ser desenhada mais de uma vez (ver
// drawLetterheadIn), como no receituário controlado, onde cada via é um
// documento separado e precisa da sua própria logo.
type letterheadImage struct {
	opts               fpdf.ImageOptions
	naturalW, naturalH float64
}

// registerLetterheadLogo abre e registra a imagem da logomarca da clínica
// no documento. ok=false (sem erro) se não houver logo configurada ou o
// arquivo não puder ser lido — nesse caso o PDF é gerado normalmente, sem
// papel timbrado.
func registerLetterheadLogo(pdf *fpdf.Fpdf, logoPath string) (letterheadImage, bool) {
	if logoPath == "" {
		return letterheadImage{}, false
	}
	f, err := os.Open(logoPath)
	if err != nil {
		return letterheadImage{}, false
	}
	defer f.Close()

	imgType := strings.ToUpper(strings.TrimPrefix(filepath.Ext(logoPath), "."))
	opts := fpdf.ImageOptions{ImageType: imgType}
	info := pdf.RegisterImageOptionsReader("clinic-logo", opts, f)
	if !pdf.Ok() || info == nil {
		return letterheadImage{}, false
	}
	w, h := info.Extent()
	return letterheadImage{opts: opts, naturalW: w, naturalH: h}, true
}

// drawWatermarkIn desenha só a marca d'água — a logo no maior tamanho
// possível sem distorcer a proporção, centralizada, bem clara — dentro da
// área [x,y,w,h], sem a logo nítida (ver drawLetterheadIn, que desenha as
// duas, e renderHeaderBox, que desenha só a nítida dentro de uma caixa).
func drawWatermarkIn(pdf *fpdf.Fpdf, img letterheadImage, x, y, w, h float64) {
	wmScale := w / img.naturalW
	if s := h / img.naturalH; s < wmScale {
		wmScale = s
	}
	wmW, wmH := img.naturalW*wmScale, img.naturalH*wmScale
	wmX, wmY := x+(w-wmW)/2, y+(h-wmH)/2

	pdf.SetAlpha(letterheadAlpha, "Normal")
	pdf.ImageOptions("clinic-logo", wmX, wmY, wmW, wmH, false, img.opts, 0, "")
	pdf.SetAlpha(1, "Normal")
}

// drawLetterheadIn desenha o papel timbrado "clássico" — marca d'água de
// fundo + logo nítida solta no canto superior esquerdo — dentro da área
// [x,y,w,h]. Usado por Prontuário/Orçamento/Fatura. Atestado e Receituário
// usam uma caixa de cabeçalho dedicada em vez da logo solta (ver
// renderHeaderBox em simple_header.go).
func drawLetterheadIn(pdf *fpdf.Fpdf, img letterheadImage, x, y, w, h, cornerMaxW, cornerMaxH float64) {
	drawWatermarkIn(pdf, img, x, y, w, h)

	cScale := cornerMaxW / img.naturalW
	if img.naturalH*cScale > cornerMaxH {
		cScale = cornerMaxH / img.naturalH
	}
	cW, cH := img.naturalW*cScale, img.naturalH*cScale
	pdf.ImageOptions("clinic-logo", x+letterheadCornerPad, y+letterheadCornerPad, cW, cH, false, img.opts, 0, "")
}

// newDocument monta um *fpdf.Fpdf com as margens/fonte padrão já usadas em
// todo PDF deste app, e — quando letterhead.LogoPath está preenchido —
// registra o papel timbrado clássico (marca d'água + logo solta no canto)
// da página inteira antes da primeira página, via SetHeaderFunc, repetindo
// automaticamente em toda página. Usado por Prontuário/Orçamento/Fatura.
func newDocument(orientation string, letterhead Letterhead) *fpdf.Fpdf {
	pdf := fpdf.New(orientation, "mm", "A4", "")
	pdf.SetMargins(12, defaultTopMargin, 12)
	pdf.SetAutoPageBreak(true, 16)

	if letterhead.LogoPath != "" {
		if img, ok := registerLetterheadLogo(pdf, letterhead.LogoPath); ok {
			// Reserva uma faixa no topo pra logo nítida não colidir com o
			// título/cabeçalho de cada documento — só quando há logo.
			pdf.SetTopMargin(letterheadTopMargin)
			pdf.SetHeaderFunc(func() {
				pageW, pageH := pdf.GetPageSize()
				drawLetterheadIn(pdf, img, 0, 0, pageW, pageH, letterheadCornerMaxW, letterheadCornerMaxH)
			})
		}
	}

	pdf.AddPage()
	return pdf
}

// newDocumentWithLogo é como newDocument, mas sem a logo solta no canto —
// só a marca d'água de fundo, repetida em toda página. Usada por Atestado e
// Receituário, que desenham a logo nítida dentro da própria caixa de
// cabeçalho (ver renderHeaderBox), não solta no canto da página. Devolve
// também a imagem já registrada (e se há logo configurada), pra quem chamou
// poder desenhar essa caixa sem reabrir o arquivo.
func newDocumentWithLogo(orientation string, letterhead Letterhead) (*fpdf.Fpdf, letterheadImage, bool) {
	pdf := fpdf.New(orientation, "mm", "A4", "")
	pdf.SetMargins(12, defaultTopMargin, 12)
	pdf.SetAutoPageBreak(true, 16)

	var img letterheadImage
	hasLogo := false
	if letterhead.LogoPath != "" {
		img, hasLogo = registerLetterheadLogo(pdf, letterhead.LogoPath)
		if hasLogo {
			pdf.SetHeaderFunc(func() {
				pageW, pageH := pdf.GetPageSize()
				drawWatermarkIn(pdf, img, 0, 0, pageW, pageH)
			})
		}
	}

	pdf.AddPage()
	return pdf, img, hasLogo
}
