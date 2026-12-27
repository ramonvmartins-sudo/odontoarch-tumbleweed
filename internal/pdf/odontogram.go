package pdf

import (
	"fmt"

	"github.com/go-pdf/fpdf"

	"odontoarch/internal/chart"
)

var upperTeeth = []int{18, 17, 16, 15, 14, 13, 12, 11, 21, 22, 23, 24, 25, 26, 27, 28}
var lowerTeeth = []int{48, 47, 46, 45, 44, 43, 42, 41, 31, 32, 33, 34, 35, 36, 37, 38}

const (
	toothSize = 8.0
	gapX      = 1.0
	midGap    = 3.0
	rowGap    = 7.0
)

var statusColorsRGB = map[string][3]int{
	"higido":    {51, 65, 85},
	"tratado":   {59, 130, 246},
	"cariado":   {239, 68, 68},
	"ausente":   {75, 85, 99},
	"planejado": {245, 158, 11},
}

var statusLabels = map[string]string{
	"higido":    "Hígido",
	"tratado":   "Tratado",
	"cariado":   "Cariado",
	"ausente":   "Ausente",
	"planejado": "Planejado",
}

var statusOrder = []string{"higido", "tratado", "cariado", "planejado", "ausente"}

var bracketColorsRGB = map[string][3]int{
	"colado":   {34, 197, 94},
	"quebrado": {249, 115, 22},
	"removido": {148, 163, 184},
}

var bracketStatusLabels = map[string]string{
	"colado":   "Bracket colado",
	"quebrado": "Bracket quebrado",
	"removido": "Bracket removido",
}

var bracketOrder = []string{"colado", "quebrado", "removido"}

var surfaceLabels = map[string]string{
	"":           "Inteiro",
	"oclusal":    "Oclusal",
	"mesial":     "Mesial",
	"distal":     "Distal",
	"vestibular": "Vestibular",
	"lingual":    "Lingual/Palatina",
}

func toothX(indexInRow int) float64 {
	x := float64(indexInRow) * (toothSize + gapX)
	if indexInRow >= 8 {
		x += midGap
	}
	return x
}

func toothKey(tooth int, surface string) string {
	return fmt.Sprintf("%d:%s", tooth, surface)
}

func renderOdontogram(pdf *fpdf.Fpdf, tr func(string) string, currentList []chart.ChartEntry) {
	sectionTitle(pdf, tr, "Odontograma")

	current := map[string]chart.ChartEntry{}
	for _, e := range currentList {
		current[toothKey(e.ToothNumber, e.Surface)] = e
	}

	left, _, _, _ := pdf.GetMargins()
	originX := left
	originY := pdf.GetY()
	upperY := originY
	lowerY := upperY + toothSize + rowGap

	for i, tooth := range upperTeeth {
		drawTooth(pdf, originX+toothX(i), upperY, tooth, i, "upper", current)
	}
	for i, tooth := range lowerTeeth {
		drawTooth(pdf, originX+toothX(i), lowerY, tooth, i, "lower", current)
	}

	pdf.SetXY(originX, lowerY+toothSize+4)
	renderLegend(pdf, tr)
}

func drawTooth(pdf *fpdf.Fpdf, x, y float64, tooth, indexInRow int, arch string, current map[string]chart.ChartEntry) {
	cx := x + toothSize/2
	cy := y + toothSize/2
	r := toothSize * 0.26

	wholeEntry, hasWhole := current[toothKey(tooth, "")]
	isMissing := hasWhole && wholeEntry.Status == "ausente"

	pdf.SetDrawColor(27, 38, 54)
	pdf.SetLineWidth(0.12)

	if isMissing {
		setFillRGB(pdf, statusColorsRGB["ausente"])
		pdf.Rect(x, y, toothSize, toothSize, "FD")
	} else {
		vestibularPos := "top"
		if arch == "lower" {
			vestibularPos = "bottom"
		}
		mesialPos := "right"
		if indexInRow >= 8 {
			mesialPos = "left"
		}
		positionSurface := map[string]string{
			"top":    ifThen(vestibularPos == "top", "vestibular", "lingual"),
			"bottom": ifThen(vestibularPos == "bottom", "vestibular", "lingual"),
			"left":   ifThen(mesialPos == "left", "mesial", "distal"),
			"right":  ifThen(mesialPos == "right", "mesial", "distal"),
		}

		tl := fpdf.PointType{X: x, Y: y}
		trp := fpdf.PointType{X: x + toothSize, Y: y}
		br := fpdf.PointType{X: x + toothSize, Y: y + toothSize}
		bl := fpdf.PointType{X: x, Y: y + toothSize}
		center := fpdf.PointType{X: cx, Y: cy}

		triangles := []struct {
			pos    string
			points []fpdf.PointType
		}{
			{"top", []fpdf.PointType{tl, trp, center}},
			{"right", []fpdf.PointType{trp, br, center}},
			{"bottom", []fpdf.PointType{br, bl, center}},
			{"left", []fpdf.PointType{bl, tl, center}},
		}
		for _, t := range triangles {
			status := faceStatus(current, tooth, positionSurface[t.pos])
			setFillRGB(pdf, statusColorsRGB[status])
			pdf.Polygon(t.points, "FD")
		}

		diamond := []fpdf.PointType{
			{X: cx, Y: cy - r}, {X: cx + r, Y: cy}, {X: cx, Y: cy + r}, {X: cx - r, Y: cy},
		}
		setFillRGB(pdf, statusColorsRGB[faceStatus(current, tooth, "oclusal")])
		pdf.Polygon(diamond, "FD")
	}

	if hasWhole && wholeEntry.BracketStatus != "" {
		setFillRGB(pdf, bracketColorsRGB[wholeEntry.BracketStatus])
		pdf.SetDrawColor(15, 23, 42)
		pdf.Circle(x+toothSize-1.3, y+1.3, 0.9, "FD")
	}

	pdf.SetFont("Arial", "", 6)
	pdf.SetTextColor(100, 116, 139)
	pdf.SetXY(x, y+toothSize+1)
	pdf.CellFormat(toothSize, 3, fmt.Sprintf("%d", tooth), "", 0, "C", false, 0, "")
}

func faceStatus(current map[string]chart.ChartEntry, tooth int, surface string) string {
	if e, ok := current[toothKey(tooth, surface)]; ok {
		return e.Status
	}
	return "higido"
}

func renderLegend(pdf *fpdf.Fpdf, tr func(string) string) {
	pdf.SetFont("Arial", "", 8)
	left, _, _, _ := pdf.GetMargins()
	x, y := pdf.GetX(), pdf.GetY()
	for _, status := range statusOrder {
		x = legendItem(pdf, tr, x, y, statusColorsRGB[status], statusLabels[status], false)
	}
	for _, b := range bracketOrder {
		x = legendItem(pdf, tr, x, y, bracketColorsRGB[b], bracketStatusLabels[b], true)
	}
	pdf.SetXY(left, y+6)
}

func legendItem(pdf *fpdf.Fpdf, tr func(string) string, x, y float64, rgb [3]int, label string, dot bool) float64 {
	pdf.SetXY(x, y)
	setFillRGB(pdf, rgb)
	pdf.SetDrawColor(15, 23, 42)
	pdf.SetLineWidth(0.1)
	swatchSize := 3.0
	if dot {
		pdf.Circle(x+swatchSize/2, y+swatchSize/2, swatchSize/2, "FD")
	} else {
		pdf.Rect(x, y, swatchSize, swatchSize, "FD")
	}
	pdf.SetTextColor(51, 65, 85)
	textX := x + swatchSize + 1.2
	pdf.SetXY(textX, y-1)
	labelW := textWidth(pdf, tr(label)) + 4
	pdf.CellFormat(labelW, 5, tr(label), "", 0, "L", false, 0, "")
	return textX + labelW
}

func textWidth(pdf *fpdf.Fpdf, s string) float64 {
	return pdf.GetStringWidth(s)
}

func setFillRGB(pdf *fpdf.Fpdf, rgb [3]int) {
	pdf.SetFillColor(rgb[0], rgb[1], rgb[2])
}

func ifThen(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
