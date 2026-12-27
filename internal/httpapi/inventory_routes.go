package httpapi

import (
	"bytes"
	"errors"
	"net/http"
	"time"

	"odontoarch/internal/inventory"
	"odontoarch/internal/pdf"
)

func (h *Handler) handleProductsList(w http.ResponseWriter, r *http.Request) {
	products, err := h.deps.Inventory.ListProducts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *Handler) handleProductCreate(w http.ResponseWriter, r *http.Request) {
	var p inventory.Product
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	created, err := h.deps.Inventory.CreateProduct(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleProductUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("productId")
	var p inventory.Product
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	updated, err := h.deps.Inventory.UpdateProduct(id, p)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleProductDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("productId")
	if err := h.deps.Inventory.DeleteProduct(id); err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleProductStockEntry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("productId")
	var body struct {
		Quantity int64 `json:"quantity"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	if err := h.deps.Inventory.AddStockEntry(id, body.Quantity, userFromContext(r).ID); err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleInventoryAlerts lista os produtos em nível crítico — chamado pelo
// frontend só depois de encerrar um atendimento (agendamento marcado como
// concluída), nunca durante, para não interromper o profissional em
// atendimento.
func (h *Handler) handleInventoryAlerts(w http.ResponseWriter, r *http.Request) {
	products, err := h.deps.Inventory.ListCriticalProducts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *Handler) handleProcedureProductsList(w http.ResponseWriter, r *http.Request) {
	procedureID := r.PathValue("procedureId")
	links, err := h.deps.Inventory.ListProcedureProducts(procedureID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, links)
}

func (h *Handler) handleProcedureProductsUpdate(w http.ResponseWriter, r *http.Request) {
	procedureID := r.PathValue("procedureId")
	var links []inventory.ProcedureProduct
	if err := decodeJSON(r, &links); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	if err := h.deps.Inventory.SetProcedureProducts(procedureID, links); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Reconsulta em vez de devolver o body recebido: o body só tem
	// productId/quantityPerUse, sem os dados do produto (join) que o
	// frontend espera de volta.
	saved, err := h.deps.Inventory.ListProcedureProducts(procedureID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *Handler) handleInventoryReportSettingsGet(w http.ResponseWriter, r *http.Request) {
	weekday, err := h.deps.Inventory.GetReportWeekday()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"weekday": weekday})
}

func (h *Handler) handleInventoryReportSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Weekday int `json:"weekday"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	if err := h.deps.Inventory.SetReportWeekday(body.Weekday); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"weekday": body.Weekday})
}

// handleInventoryConsumptionPDFOpen gera o link de uso único para o PDF de
// consumo de estoque num intervalo (?from=&to=, formato AAAA-MM-DD; sem eles,
// os últimos 7 dias). Não é vinculado a paciente — mesmo padrão de token de
// orcamento_routes.go, mas via createReportRange.
func (h *Handler) handleInventoryConsumptionPDFOpen(w http.ResponseWriter, r *http.Request) {
	to := r.URL.Query().Get("to")
	from := r.URL.Query().Get("from")
	if to == "" {
		to = time.Now().Format("2006-01-02")
	}
	if from == "" {
		toDate, err := time.Parse("2006-01-02", to)
		if err != nil {
			toDate = time.Now()
		}
		from = toDate.AddDate(0, 0, -7).Format("2006-01-02")
	}

	token := h.pdfTokens.createReportRange(pdfTokenInventoryConsumption, from, to)
	h.respondPDFLink(w, r, token)
}

func (h *Handler) renderInventoryConsumptionPDF(from, to string) ([]byte, error) {
	toExclusive, err := time.Parse("2006-01-02", to)
	if err != nil {
		toExclusive = time.Now()
	}
	toExclusive = toExclusive.AddDate(0, 0, 1)

	rows, err := h.deps.Inventory.ConsumptionSince(from+"T00:00:00Z", toExclusive.Format("2006-01-02")+"T00:00:00Z")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	err = pdf.RenderInventoryConsumption(&buf, pdf.InventoryConsumptionData{From: from, To: to, Rows: rows})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (h *Handler) handleShoppingListPDFOpen(w http.ResponseWriter, r *http.Request) {
	token := h.pdfTokens.createReportRange(pdfTokenShoppingList, "", "")
	h.respondPDFLink(w, r, token)
}

func (h *Handler) renderShoppingListPDF() ([]byte, error) {
	products, err := h.deps.Inventory.ListCriticalProducts()
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := pdf.RenderShoppingList(&buf, pdf.ShoppingListData{Products: products}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
