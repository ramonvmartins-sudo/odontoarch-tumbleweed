package httpapi

import (
	"fmt"
	"net/http"
)

// handlePDFView é a única rota pública (sem cookie) do servidor: recebe o
// token de uso único gerado por uma rota autenticada de "abrir PDF" e
// devolve o PDF correspondente. Fica fora do requireAuth de propósito — veja
// o comentário em pdf_tokens.go.
func (h *Handler) handlePDFView(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	t, ok := h.pdfTokens.consume(token)
	if !ok {
		writeError(w, http.StatusNotFound, "link expirado ou inválido")
		return
	}

	var (
		data     []byte
		err      error
		filename string
	)
	switch t.kind {
	case pdfTokenProntuario:
		data, err = h.renderProntuarioPDF(t.patientID, t.professionalName)
		filename = fmt.Sprintf("prontuario-%s.pdf", t.patientID)
	case pdfTokenPatientDocuments:
		data, err = h.renderPatientDocumentsPDF(t.patientID, t.professionalName)
		filename = fmt.Sprintf("documentos-%s.pdf", t.patientID)
	case pdfTokenOrcamento:
		data, err = h.renderOrcamentoPDF(t.patientID, t.professionalName)
		filename = fmt.Sprintf("orcamento-%s.pdf", t.patientID)
	case pdfTokenFatura:
		data, err = h.renderFaturaPDF(t.patientID, t.professionalName)
		filename = fmt.Sprintf("fatura-%s.pdf", t.patientID)
	case pdfTokenInventoryConsumption:
		data, err = h.renderInventoryConsumptionPDF(t.from, t.to)
		filename = fmt.Sprintf("consumo-estoque-%s-a-%s.pdf", t.from, t.to)
	case pdfTokenShoppingList:
		data, err = h.renderShoppingListPDF()
		filename = "lista-de-compras.pdf"
	case pdfTokenAtestado:
		data, err = h.renderAtestadoPDF(t.patientID)
		filename = fmt.Sprintf("atestado-%s.pdf", t.patientID)
	case pdfTokenReceituario:
		data, err = h.renderReceituarioPDF(t.patientID)
		filename = fmt.Sprintf("receituario-%s.pdf", t.patientID)
	case pdfTokenContrato:
		data, err = h.renderContratoPDF(t.patientID)
		filename = fmt.Sprintf("contrato-%s.pdf", t.patientID)
	default:
		writeError(w, http.StatusNotFound, "link inválido")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, filename))
	w.Write(data)
}
