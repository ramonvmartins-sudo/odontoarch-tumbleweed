package httpapi

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"odontoarch/internal/backup"
)

// maxRestoreUploadSize é generoso de propósito: o zip de backup cresce junto
// com os documentos anexados ao longo dos anos de uso da clínica.
const maxRestoreUploadSize = 1 << 30 // 1GB

// handleBackup serve o zip diretamente para quem navegar até aqui com uma
// sessão válida (ex: outro computador na LAN acessando pelo navegador
// normal, onde um <a href> de download funciona sem nenhum truque). A janela
// desktop usa handleBackupOpen abaixo, não esta rota.
func (h *Handler) handleBackup(w http.ResponseWriter, r *http.Request) {
	writeBackupZip(h, w)
}

// handleBackupOpen gera um link de uso único para o backup, para abrir no
// navegador padrão do sistema — mesmo padrão de respondPDFLink/pdfTokens.
// Necessário porque a WebView desktop (WebKitGTK) não trata downloads
// disparados por navegação dentro da própria janela: um <a href> comum pra
// uma rota autenticada simplesmente não faz nada visível (é exatamente o
// bug que motivou essa rota existir). Abrindo no navegador do sistema, o
// download acontece normalmente e cai na pasta de downloads padrão do
// usuário.
func (h *Handler) handleBackupOpen(w http.ResponseWriter, r *http.Request) {
	token := h.pdfTokens.create(pdfTokenBackup, "", "")
	h.respondDownloadLink(w, r, "/api/backup-download/"+token)
}

// handleBackupDownload serve o zip a partir de um token de uso único —
// rota pública (sem cookie de sessão) de propósito, pelo mesmo motivo de
// handlePDFView: o navegador externo aberto por handleBackupOpen não tem a
// sessão da janela desktop.
func (h *Handler) handleBackupDownload(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if _, ok := h.pdfTokens.consume(token); !ok {
		writeError(w, http.StatusNotFound, "link expirado ou inválido")
		return
	}
	writeBackupZip(h, w)
}

func writeBackupZip(h *Handler, w http.ResponseWriter) {
	filename := fmt.Sprintf("odontoarch-backup-%s.zip", time.Now().Format("2006-01-02-1504"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))

	if err := h.deps.Backup.WriteZip(w); err != nil {
		// Os cabeçalhos (e possivelmente parte do corpo) já podem ter sido
		// enviados nesse ponto, então só registramos o erro no servidor.
		log.Printf("erro ao gerar backup: %v", err)
	}
}

// handleBackupRestore recebe um .zip de backup, valida e extrai para a
// pasta de staging (ver internal/backup.Service.StageRestore) — a
// restauração de fato só acontece no próximo start do app (ver
// internal/db.ApplyPendingRestore), nunca com ele já rodando. Rota
// autenticada — uso normal, pela tela de Configurações.
func (h *Handler) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	stageRestoreFromRequest(h, w, r)
}

// handleBackupRestoreSetup é o equivalente desta rota para quando ainda não
// existe nenhuma conta cadastrada — mesmo cenário que justifica
// handleAuthSetup não exigir login (auth_routes.go): numa instalação nova
// (ou reinstalada do zero) que precisa começar já restaurando um backup, não
// há como logar antes de restaurar, porque ainda não existe usuário nenhum.
// Fica pública só enquanto isso for verdade — na primeira conta criada
// (setup normal ou pelo próprio backup restaurado), esta rota passa a
// recusar, e a restauração volta a exigir login normalmente.
func (h *Handler) handleBackupRestoreSetup(w http.ResponseWriter, r *http.Request) {
	hasUser, err := h.deps.Auth.HasAnyUser()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if hasUser {
		writeError(w, http.StatusForbidden, "já existe uma conta cadastrada — restaure pela tela de Configurações")
		return
	}
	stageRestoreFromRequest(h, w, r)
}

func stageRestoreFromRequest(h *Handler, w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRestoreUploadSize)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "arquivo inválido ou maior que 1GB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "nenhum arquivo enviado")
		return
	}
	defer file.Close()

	if err := h.deps.Backup.StageRestore(file, header.Size); err != nil {
		if errors.Is(err, backup.ErrInvalidBackup) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"staged": true})
}

// handleSystemQuit encerra o app — chamado pelo frontend logo depois de uma
// restauração de backup ser staged com sucesso, pra garantir que o usuário
// não continue usando a sessão antiga (ver App.Quit). Rota autenticada —
// uso normal, pela tela de Configurações.
func (h *Handler) handleSystemQuit(w http.ResponseWriter, r *http.Request) {
	quitAppAfterResponse(h, w)
}

// handleSystemQuitSetup é o par de handleBackupRestoreSetup: fecha o app
// depois do staging feito antes de existir qualquer conta — mesma
// justificativa e mesma janela de disponibilidade (só enquanto HasAnyUser
// for false).
func (h *Handler) handleSystemQuitSetup(w http.ResponseWriter, r *http.Request) {
	hasUser, err := h.deps.Auth.HasAnyUser()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if hasUser {
		writeError(w, http.StatusForbidden, "já existe uma conta cadastrada")
		return
	}
	quitAppAfterResponse(h, w)
}

func quitAppAfterResponse(h *Handler, w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if h.deps.QuitApp != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			h.deps.QuitApp()
		}()
	}
}
