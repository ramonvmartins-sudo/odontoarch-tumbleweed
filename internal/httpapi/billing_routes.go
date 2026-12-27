package httpapi

import (
	"errors"
	"net/http"

	"odontoarch/internal/billing"
)

type billingResponse struct {
	billing.PatientBalance
	Payments []billing.Payment `json:"payments"`
}

func (h *Handler) handleBillingGet(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	balance, err := h.deps.Billing.Balance(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payments, err := h.deps.Billing.ListPayments(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, billingResponse{PatientBalance: balance, Payments: payments})
}

func (h *Handler) handlePaymentCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	var p billing.Payment
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	p.PatientID = patientID
	p.CreatedBy = userFromContext(r).ID

	created, err := h.deps.Billing.CreatePayment(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handlePaymentDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("paymentId")
	if err := h.deps.Billing.DeletePayment(id); err != nil {
		if errors.Is(err, billing.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
