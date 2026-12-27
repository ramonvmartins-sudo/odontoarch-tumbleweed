package httpapi

import "net/http"

func (h *Handler) handleReportPatientsSeen(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "parâmetros 'from' e 'to' são obrigatórios")
		return
	}
	list, err := h.deps.Reports.PatientsSeen(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleReportRevenue(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "parâmetros 'from' e 'to' são obrigatórios")
		return
	}
	summary, err := h.deps.Reports.Revenue(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
