package httpapi

import (
	"errors"
	"net/http"

	"odontoarch/internal/generalnotes"
)

func (h *Handler) handleGeneralNotesList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	notes, err := h.deps.GeneralNotes.List(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, notes)
}

// handleGeneralNotesBatchCreate salva uma ou mais notas gerais de uma vez,
// todas com o mesmo GroupID — usado pelo botão "Salvar intervenções" do
// odontograma junto com o lote de chart_entries.
func (h *Handler) handleGeneralNotesBatchCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	var body struct {
		Notes   []generalnotes.Note `json:"notes"`
		GroupID string              `json:"groupId"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	userID := userFromContext(r).ID
	for i := range body.Notes {
		body.Notes[i].PatientID = patientID
		body.Notes[i].CreatedBy = userID
	}

	created, err := h.deps.GeneralNotes.CreateBatch(body.Notes, body.GroupID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleGeneralNoteDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("noteId")
	if err := h.deps.GeneralNotes.Delete(id); err != nil {
		if errors.Is(err, generalnotes.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
