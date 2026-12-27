package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxLogoUploadSize é bem menor que maxUploadSize (documents_routes.go) —
// uma logomarca não precisa de 50MB.
const maxLogoUploadSize = 5 << 20 // 5 MB

func (h *Handler) handleLogoUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxLogoUploadSize)
	if err := r.ParseMultipartForm(maxLogoUploadSize); err != nil {
		writeError(w, http.StatusBadRequest, "arquivo inválido ou maior que 5MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "nenhum arquivo enviado")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		writeError(w, http.StatusBadRequest, "formato inválido — use PNG ou JPG")
		return
	}

	if _, err := h.deps.Settings.UploadLogo(file, ext); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleLogoRemove(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Settings.RemoveLogo(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleLogoFile serve os bytes da logo atual — usado só para a preview em
// Configurações (<img src="/api/settings/logo/file">); a geração de PDF lê
// o arquivo direto do disco (ver httpapi.currentLetterhead).
func (h *Handler) handleLogoFile(w http.ResponseWriter, r *http.Request) {
	path, err := h.deps.Settings.GetLogoPath()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeError(w, http.StatusNotFound, "nenhuma logo configurada")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "arquivo não encontrado no disco")
		return
	}
	defer f.Close()
	http.ServeContent(w, r, path, time.Time{}, f)
}
