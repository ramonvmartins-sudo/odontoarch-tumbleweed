package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"odontoarch/internal/documents"
)

const maxUploadSize = 50 << 20 // 50 MB

func (h *Handler) handleDocumentsList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	docs, err := h.deps.Documents.List(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, docs)
}

func (h *Handler) handleDocumentUpload(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		writeError(w, http.StatusBadRequest, "arquivo inválido ou maior que 50MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "nenhum arquivo enviado")
		return
	}
	defer file.Close()

	phase := r.FormValue("phase")
	createdBy := userFromContext(r).ID
	doc, err := h.deps.Documents.Upload(patientID, header.Filename, phase, createdBy, file)
	if err != nil {
		if errors.Is(err, documents.ErrInvalidPhase) || errors.Is(err, documents.ErrUnsupportedType) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (h *Handler) handleDocumentDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("docId")
	doc, err := h.deps.Documents.Get(id)
	if err != nil {
		if errors.Is(err, documents.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	f, err := os.Open(h.deps.Documents.FullPath(doc))
	if err != nil {
		writeError(w, http.StatusNotFound, "arquivo não encontrado no disco")
		return
	}
	defer f.Close()

	if doc.MimeType != "" {
		w.Header().Set("Content-Type", doc.MimeType)
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, doc.OriginalName))
	http.ServeContent(w, r, doc.OriginalName, time.Time{}, f)
}

func (h *Handler) handleDocumentDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("docId")
	if err := h.deps.Documents.Delete(id); err != nil {
		if errors.Is(err, documents.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
