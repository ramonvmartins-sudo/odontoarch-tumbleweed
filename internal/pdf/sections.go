package pdf

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/go-pdf/fpdf/contrib/gofpdi"

	"odontoarch/internal/chart"
	"odontoarch/internal/documents"
	"odontoarch/internal/ortho"
)

// terminalStatuses são os estados "de repouso" de uma face/dente — ao
// alcançar um deles, um episódio clínico se encerra (ver
// groupHistoryIntoEpisodes). Espelha frontend/src/lib/chart.ts
// TERMINAL_STATUSES.
var terminalStatuses = map[string]bool{"tratado": true, "ausente": true, "higido": true}

type historyEpisode struct {
	kind        string // "status" | "bracket"
	toothNumber int
	surface     string // sempre "" (dente inteiro) para episódios de bracket
	events      []chart.ChartEntry
}

// groupHistoryIntoEpisodes reagrupa o histórico achatado (um registro por
// mudança) em episódios clínicos, sem descartar nenhum evento — espelha
// frontend/src/lib/chart.ts groupHistoryIntoEpisodes; mesma lógica, mesmas
// duas trilhas por dente (status de face e bracket — uma entrada com
// bracket nunca entra na trilha de status, nem sendo o primeiro registro da
// face), pra tela e PDF mostrarem o histórico de forma consistente. Ver
// comentário da função irmã no frontend pra explicação completa da regra
// de fechamento de episódio.
func groupHistoryIntoEpisodes(history []chart.ChartEntry) []historyEpisode {
	chronological := make([]chart.ChartEntry, len(history))
	for i, e := range history {
		chronological[len(history)-1-i] = e
	}

	type faceKey struct {
		tooth   int
		surface string
	}

	statusEpisodesByFace := map[faceKey][]*historyEpisode{}
	faceOrder := []faceKey{}
	lastStatusByFace := map[faceKey]string{}
	bracketEpisodeByTooth := map[int]*historyEpisode{}
	toothOrder := []int{}

	for _, entry := range chronological {
		key := faceKey{entry.ToothNumber, entry.Surface}
		previousStatus, hadPrevious := lastStatusByFace[key]
		lastStatusByFace[key] = entry.Status

		// Uma entrada com BracketStatus preenchido nunca entra na trilha de
		// status, nem sendo o primeiro registro da face: só o fato do
		// bracket é digno de virar episódio. StatusSilent (ver
		// chart.ChartEntry) cobre o caso sem bracket: mudança de status que
		// também não é fato clínico (ex: face virando "higido" só porque um
		// bracket foi colado nela). Espelha a mesma regra do frontend em
		// chart.ts groupHistoryIntoEpisodes.
		if !entry.StatusSilent && entry.BracketStatus == "" {
			episodes := statusEpisodesByFace[key]
			var open *historyEpisode
			if len(episodes) > 0 {
				open = episodes[len(episodes)-1]
			}
			startsNew := open == nil || (hadPrevious && terminalStatuses[previousStatus] && previousStatus != entry.Status)
			if startsNew {
				if len(episodes) == 0 {
					faceOrder = append(faceOrder, key)
				}
				episodes = append(episodes, &historyEpisode{
					kind: "status", toothNumber: entry.ToothNumber, surface: entry.Surface,
					events: []chart.ChartEntry{entry},
				})
				statusEpisodesByFace[key] = episodes
			} else {
				open.events = append(open.events, entry)
			}
		}

		if entry.BracketStatus != "" {
			ep, ok := bracketEpisodeByTooth[entry.ToothNumber]
			if !ok {
				ep = &historyEpisode{kind: "bracket", toothNumber: entry.ToothNumber}
				bracketEpisodeByTooth[entry.ToothNumber] = ep
				toothOrder = append(toothOrder, entry.ToothNumber)
			}
			ep.events = append(ep.events, entry)
		}
	}

	all := make([]historyEpisode, 0, len(faceOrder)+len(toothOrder))
	for _, key := range faceOrder {
		for _, ep := range statusEpisodesByFace[key] {
			all = append(all, *ep)
		}
	}
	for _, tooth := range toothOrder {
		all = append(all, *bracketEpisodeByTooth[tooth])
	}

	sort.SliceStable(all, func(i, j int) bool {
		li := all[i].events[len(all[i].events)-1].RecordedAt
		lj := all[j].events[len(all[j].events)-1].RecordedAt
		return li > lj // mais recente primeiro
	})
	return all
}

func episodeTitle(ep historyEpisode) string {
	if ep.kind == "bracket" {
		return fmt.Sprintf("Dente %d — Bracket", ep.toothNumber)
	}
	return fmt.Sprintf("Dente %d — %s", ep.toothNumber, surfaceLabels[ep.surface])
}

func episodeEventLabel(ep historyEpisode, e chart.ChartEntry) string {
	if ep.kind == "bracket" {
		return bracketStatusLabels[e.BracketStatus]
	}
	return statusLabels[e.Status]
}

// renderChartHistory imprime um cartão por episódio clínico (cabeçalho com
// dente/face e status final, seguido de cada evento bruto indentado) em vez
// de uma tabela achatada — reduz a repetição visual de dente/face em toda
// linha, mas continua imprimindo 100% dos eventos (nada é omitido, só
// reorganizado), já que este PDF é o prontuário oficial do paciente.
func renderChartHistory(pdf *fpdf.Fpdf, tr func(string) string, history []chart.ChartEntry) {
	sectionTitle(pdf, tr, "Histórico do odontograma (evoluções)")

	episodes := groupHistoryIntoEpisodes(history)
	if len(episodes) == 0 {
		pdf.SetFont("Arial", "I", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(0, 6, tr("Nenhum registro."), "", 1, "L", false, 0, "")
		return
	}

	pageW, pageH := pdf.GetPageSize()
	left, _, right, bottom := pdf.GetMargins()
	maxWidth := pageW - left - right

	for _, ep := range episodes {
		if pdf.GetY()+6 > pageH-bottom {
			pdf.AddPage()
		}
		pdf.SetFont("Arial", "B", 9)
		pdf.SetTextColor(15, 23, 42)
		lastStatus := statusLabels[ep.events[len(ep.events)-1].Status]
		if ep.kind == "bracket" {
			lastStatus = bracketStatusLabels[ep.events[len(ep.events)-1].BracketStatus]
		}
		header := fmt.Sprintf("%s — %s", episodeTitle(ep), lastStatus)
		pdf.CellFormat(0, 6, truncateToWidth(pdf, tr, header, maxWidth), "", 1, "L", false, 0, "")

		pdf.SetFont("Arial", "", 8.5)
		pdf.SetTextColor(51, 65, 85)
		for _, e := range ep.events {
			if pdf.GetY()+5 > pageH-bottom {
				pdf.AddPage()
			}
			line := fmt.Sprintf("    %s — %s", formatDateTimeBR(e.RecordedAt), episodeEventLabel(ep, e))
			if e.Note != "" {
				line += " · " + e.Note
			}
			line += " · " + orEmDash(e.CreatedByName)
			pdf.CellFormat(0, 5, truncateToWidth(pdf, tr, line, maxWidth), "", 1, "L", false, 0, "")
		}
		pdf.Ln(2)
	}
}

var archLabels = map[string]string{
	"superior": "Superior",
	"inferior": "Inferior",
	"ambos":    "Ambos os arcos",
}

var orthoStatusLabels = map[string]string{
	"ativo":        "Ativo",
	"concluido":    "Concluído",
	"interrompido": "Interrompido",
}

var procedureLabels = map[string]string{
	"ativacao":       "Ativação",
	"troca_elastico": "Troca de elástico",
	"colagem":        "Colagem",
	"manutencao":     "Manutenção",
	"remocao":        "Remoção",
	"outro":          "Outro",
}

func renderOrtho(pdf *fpdf.Fpdf, tr func(string) string, treatments []ortho.OrthoTreatment) {
	sectionTitle(pdf, tr, "Ortodontia")

	if len(treatments) == 0 {
		pdf.SetFont("Arial", "I", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(0, 6, tr("Nenhum tratamento ortodôntico registrado."), "", 1, "L", false, 0, "")
		return
	}

	visitHeaders := []string{"Data", "Fio sup.", "Fio inf.", "Procedimento", "Notas", "Próx. ativação", "Por"}
	visitWidths := []float64{20, 24, 24, 28, 46, 24, 20}

	for i, t := range treatments {
		if i > 0 {
			pdf.Ln(2)
		}
		pdf.SetFont("Arial", "B", 10.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(0, 6, tr(fmt.Sprintf("%s — %s (%s)", t.ApplianceType, archLabels[t.Arch], orthoStatusLabels[t.Status])), "", 1, "L", false, 0, "")

		pdf.SetFont("Arial", "", 8.5)
		pdf.SetTextColor(100, 116, 139)
		meta := fmt.Sprintf("Início: %s", formatDateOnlyBR(t.StartDate))
		if t.ExpectedEndDate != "" {
			meta += fmt.Sprintf(" · Previsão: %s", formatDateOnlyBR(t.ExpectedEndDate))
		}
		if t.CreatedByName != "" {
			meta += fmt.Sprintf(" · Criado por %s", t.CreatedByName)
		}
		pdf.CellFormat(0, 5, tr(meta), "", 1, "L", false, 0, "")
		if t.Notes != "" {
			pdf.SetFont("Arial", "I", 8.5)
			pdf.MultiCell(0, 5, tr(t.Notes), "", "L", false)
		}
		pdf.Ln(1)

		visitRows := make([][]string, 0, len(t.Visits))
		for _, v := range t.Visits {
			procedure := procedureLabels[v.ProcedureType]
			if procedure == "" {
				procedure = v.ProcedureType
			}
			nextActivation := "—"
			if v.NextVisitWeeks != nil {
				nextActivation = fmt.Sprintf("%d semanas", *v.NextVisitWeeks)
			}
			visitRows = append(visitRows, []string{
				formatDateOnlyBR(v.VisitDate),
				orEmDash(v.UpperWire),
				orEmDash(v.LowerWire),
				orEmDash(procedure),
				orEmDash(v.Notes),
				nextActivation,
				orEmDash(v.CreatedByName),
			})
		}
		drawTable(pdf, tr, visitHeaders, visitWidths, visitRows)
	}
}

var phaseLabels = map[string]string{
	"inicial":   "Inicial",
	"meio":      "Meio do tratamento",
	"final":     "Final",
	"contencao": "Contenção",
	"":          "Geral",
}

// docCaptionHeight é a altura ocupada por renderDocumentCaption (duas linhas
// de texto + respiro), usada pra reservar espaço junto do conteúdo antes de
// decidir se cabe na página atual. docBlockGap é o respiro entre o fim de um
// documento e a legenda do próximo, quando os dois cabem na mesma página.
const (
	docCaptionHeight = 13.0
	docBlockGap      = 4.0
)

// renderDocuments embute o conteúdo real de cada documento anexado no PDF do
// prontuário — imagem é desenhada como imagem, PDF é mesclado página a
// página (ver renderDocumentEntry) — em vez de só listar nome/tipo numa
// tabela, que não mostrava nada do conteúdo pro dentista nem pro paciente.
// Documentos fluem em sequência (como o histórico do odontograma): só pulam
// de página quando não cabem mais na atual, então várias imagens pequenas
// dividem a mesma página em vez de cada uma "ganhar" uma folha inteira.
func renderDocuments(pdf *fpdf.Fpdf, tr func(string) string, docs []documents.Document, open DocumentOpener) {
	sectionTitle(pdf, tr, "Documentos")

	if len(docs) == 0 {
		pdf.SetFont("Arial", "I", 9)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(0, 6, tr("Nenhum documento anexado."), "", 1, "L", false, 0, "")
		return
	}

	for _, d := range docs {
		renderDocumentEntry(pdf, tr, d, open)
	}
}

// ensureSpace pula pra próxima página se a altura necessária não couber no
// espaço restante da página atual. Usada pra manter a legenda de um
// documento grudada no início do seu conteúdo (nunca a legenda numa página e
// o conteúdo na seguinte) e pra decidir, documento a documento, se ele cabe
// junto do anterior ou precisa de página nova.
func ensureSpace(pdf *fpdf.Fpdf, height float64) {
	_, pageH := pdf.GetPageSize()
	_, _, _, bottom := pdf.GetMargins()
	if pdf.GetY()+height > pageH-bottom {
		pdf.AddPage()
	}
}

// renderDocumentEntry desenha a legenda do documento (nome/fase/data/por)
// seguida do conteúdo embutido: imagem redimensionada pra caber na largura
// da página, ou todas as páginas do PDF anexado mescladas como conteúdo do
// prontuário. Formatos que o app não aceita mais no upload (ver
// documents.allowedMimeTypes) — restos de dados antigos — caem no aviso de
// pré-visualização indisponível em vez de quebrar a geração do PDF inteiro.
func renderDocumentEntry(pdf *fpdf.Fpdf, tr func(string) string, d documents.Document, open DocumentOpener) {
	if open == nil {
		renderDocumentFallback(pdf, tr, d, "Não foi possível carregar o arquivo.")
		return
	}
	rc, err := open(d)
	if err != nil {
		renderDocumentFallback(pdf, tr, d, "Arquivo não encontrado no disco.")
		return
	}
	defer rc.Close()

	switch mime := strings.ToLower(d.MimeType); {
	case strings.HasPrefix(mime, "image/"):
		renderDocumentImage(pdf, tr, d, rc)
	case mime == "application/pdf":
		renderDocumentPDF(pdf, tr, d, rc)
	default:
		renderDocumentFallback(pdf, tr, d, "Pré-visualização não disponível para este tipo de arquivo.")
	}
}

// renderDocumentFallback imprime a legenda seguida de um aviso em itálico,
// pro caso do documento não poder ser mostrado (arquivo ausente, tipo não
// suportado etc.) — ainda participa do fluxo normal de página (ensureSpace +
// docBlockGap) como qualquer outro documento.
func renderDocumentFallback(pdf *fpdf.Fpdf, tr func(string) string, d documents.Document, msg string) {
	ensureSpace(pdf, docCaptionHeight+6)
	renderDocumentCaption(pdf, tr, d)
	pdf.SetFont("Arial", "I", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, tr(msg), "", 1, "L", false, 0, "")
	pdf.Ln(docBlockGap)
}

func renderDocumentCaption(pdf *fpdf.Fpdf, tr func(string) string, d documents.Document) {
	pageW, _ := pdf.GetPageSize()
	left, _, right, _ := pdf.GetMargins()
	maxWidth := pageW - left - right

	pdf.SetFont("Arial", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(0, 6, truncateToWidth(pdf, tr, d.OriginalName, maxWidth), "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(100, 116, 139)
	meta := fmt.Sprintf("Fase: %s · Enviado em %s · Por %s",
		phaseLabels[d.Phase], formatDateTimeBR(d.UploadedAt), orEmDash(d.CreatedByName))
	pdf.CellFormat(0, 5, truncateToWidth(pdf, tr, meta, maxWidth), "", 1, "L", false, 0, "")
	pdf.Ln(2)
}

// imageTypeFromMime traduz o MIME type gravado no documento pro identificador
// que o fpdf espera. Só cobre os formatos que o upload ainda aceita — o fpdf
// nativamente só sabe decodificar JPG/PNG/GIF (ver ImageOptions em
// go-pdf/fpdf), então não há como embutir webp/heic/etc. mesmo que algum
// registro antigo no banco tenha um desses.
func imageTypeFromMime(mime string) string {
	switch mime {
	case "image/jpeg", "image/jpg":
		return "JPG"
	case "image/png":
		return "PNG"
	case "image/gif":
		return "GIF"
	default:
		return ""
	}
}

// renderDocumentImage desenha a legenda seguida da imagem, reduzida (nunca
// ampliada) pra caber na largura da página e limitada em altura ao que uma
// página cheia comportaria — não ao espaço restante da página atual, que é
// só quem decide (via ensureSpace) se esse bloco continua onde está ou pula
// pra próxima. É isso que deixa várias imagens pequenas dividirem a mesma
// página em vez de cada uma vir sozinha numa folha.
func renderDocumentImage(pdf *fpdf.Fpdf, tr func(string) string, d documents.Document, r io.Reader) {
	imgType := imageTypeFromMime(strings.ToLower(d.MimeType))
	if imgType == "" {
		renderDocumentFallback(pdf, tr, d, "Formato de imagem não suportado para pré-visualização.")
		return
	}

	imgName := "doc-" + d.ID
	opts := fpdf.ImageOptions{ImageType: imgType, ReadDpi: true}
	info := pdf.RegisterImageOptionsReader(imgName, opts, r)
	if !pdf.Ok() || info == nil {
		pdf.ClearError()
		renderDocumentFallback(pdf, tr, d, "Não foi possível ler a imagem.")
		return
	}

	imgW, imgH := info.Extent()
	if imgW <= 0 || imgH <= 0 {
		renderDocumentFallback(pdf, tr, d, "Não foi possível ler a imagem.")
		return
	}

	pageW, pageH := pdf.GetPageSize()
	left, top, right, bottom := pdf.GetMargins()
	maxW := pageW - left - right
	maxHFullPage := pageH - top - bottom - docCaptionHeight

	scale := maxW / imgW
	if s := maxHFullPage / imgH; s < scale {
		scale = s
	}
	if scale > 1 {
		scale = 1
	}
	w, h := imgW*scale, imgH*scale

	ensureSpace(pdf, docCaptionHeight+h)
	renderDocumentCaption(pdf, tr, d)

	x := left + (maxW-w)/2
	pdf.ImageOptions(imgName, x, pdf.GetY(), w, h, true, opts, 0, "")
	pdf.Ln(docBlockGap)
}

// renderDocumentPDF mescla todas as páginas do PDF anexado no prontuário
// sendo gerado, via gofpdi (import de página como template). Cada página do
// anexo é redimensionada (sem distorcer) pro tamanho que ocuparia numa
// página cheia do prontuário e então flui como qualquer outro bloco — a
// primeira entra logo abaixo da legenda, e cada uma só pula pra página nova
// se não couber mais embaixo da anterior (ver ensureSpace). Um PDF anexado
// de página pequena (um recibo, por exemplo) não desperdiça uma folha
// inteira; um de página cheia (um exame escaneado) naturalmente ocupa a
// página toda e empurra a próxima pra seguinte.
func renderDocumentPDF(pdf *fpdf.Fpdf, tr func(string) string, d documents.Document, r io.Reader) {
	data, err := io.ReadAll(r)
	if err != nil {
		renderDocumentFallback(pdf, tr, d, "Não foi possível ler o arquivo PDF.")
		return
	}

	importer := gofpdi.NewImporter()
	left, top, right, bottom := pdf.GetMargins()
	pageW, pageH := pdf.GetPageSize()
	maxW := pageW - left - right
	maxHFullPage := pageH - top - bottom

	// importPage importa a página `page` do anexo e devolve seu template id
	// e as dimensões já escaladas (sem exceder o que caberia numa página
	// cheia do prontuário) — mas não desenha nada, quem chama decide onde.
	importPage := func(page int) (tplID int, w, h float64, ok bool) {
		rs := io.ReadSeeker(bytes.NewReader(data))
		tplID = importer.ImportPageFromStream(pdf, &rs, page, "/MediaBox")
		if !pdf.Ok() {
			pdf.ClearError()
			return 0, 0, 0, false
		}
		size := importer.GetPageSizes()[page]["/MediaBox"]
		if size["w"] <= 0 || size["h"] <= 0 {
			return 0, 0, 0, false
		}
		scale := maxW / size["w"]
		if s := maxHFullPage / size["h"]; s < scale {
			scale = s
		}
		return tplID, size["w"] * scale, size["h"] * scale, true
	}

	tplID, w, h, ok := importPage(1)
	if !ok {
		renderDocumentFallback(pdf, tr, d, "Não foi possível importar o PDF anexado.")
		return
	}
	ensureSpace(pdf, docCaptionHeight+h)
	renderDocumentCaption(pdf, tr, d)
	importer.UseImportedTemplate(pdf, tplID, left+(maxW-w)/2, pdf.GetY(), w, h)
	pdf.SetY(pdf.GetY() + h)
	pdf.Ln(docBlockGap)

	// GetPageSizes() reflete o documento inteiro (o parse acontece ao ler o
	// stream, não por página importada), então já dá a contagem real de
	// páginas sem precisar reimportar a primeira de novo.
	pageCount := len(importer.GetPageSizes())
	for page := 2; page <= pageCount; page++ {
		tplID, w, h, ok := importPage(page)
		if !ok {
			continue
		}
		ensureSpace(pdf, h)
		importer.UseImportedTemplate(pdf, tplID, left+(maxW-w)/2, pdf.GetY(), w, h)
		pdf.SetY(pdf.GetY() + h)
		pdf.Ln(docBlockGap)
	}
}
