package httpapi

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Os PDFs precisam abrir no navegador padrão do sistema (via
// runtime.BrowserOpenURL), não na janela do app — e o navegador externo não
// tem o cookie de sessão do WebView. Por isso a rota de visualização usa um
// token de uso único e curta duração em vez do cookie de autenticação:
// gerado por uma chamada autenticada, consumido uma única vez pela rota
// pública que efetivamente serve o PDF.
const pdfTokenTTL = 2 * time.Minute

type pdfTokenKind string

const (
	pdfTokenProntuario           pdfTokenKind = "prontuario"
	pdfTokenPatientDocuments     pdfTokenKind = "patient_documents"
	pdfTokenOrcamento            pdfTokenKind = "orcamento"
	pdfTokenFatura               pdfTokenKind = "fatura"
	pdfTokenInventoryConsumption pdfTokenKind = "inventory_consumption"
	pdfTokenShoppingList         pdfTokenKind = "shopping_list"
	pdfTokenAtestado             pdfTokenKind = "atestado"
	pdfTokenReceituario          pdfTokenKind = "receituario"
	pdfTokenContrato             pdfTokenKind = "contrato"
	// pdfTokenBackup não é um PDF — reaproveita este mesmo mecanismo de
	// token de uso único (ver handleBackupOpen/handleBackupDownload em
	// backup_routes.go) porque o problema é idêntico: abrir um download no
	// navegador padrão do sistema a partir da janela desktop, que não tem a
	// sessão autenticada da WebView.
	pdfTokenBackup pdfTokenKind = "backup"
)

type pdfToken struct {
	kind pdfTokenKind
	// patientID é reaproveitado para carregar o ID do atestado/receituário
	// nos kinds pdfTokenAtestado/pdfTokenReceituario — um paciente pode ter
	// vários, então o token precisa apontar pro registro específico, não pro
	// paciente; o paciente é resolvido a partir do registro na hora de
	// renderizar (ver handlePDFView).
	patientID        string
	professionalName string
	// from/to só são usados pelo relatório de consumo de estoque, que não é
	// vinculado a um paciente (ver inventory_routes.go).
	from    string
	to      string
	expires time.Time
}

type pdfTokenStore struct {
	mu     sync.Mutex
	tokens map[string]pdfToken
}

func newPDFTokenStore() *pdfTokenStore {
	return &pdfTokenStore{tokens: map[string]pdfToken{}}
}

func (s *pdfTokenStore) create(kind pdfTokenKind, patientID, professionalName string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evictExpiredLocked()
	token := uuid.NewString()
	s.tokens[token] = pdfToken{
		kind:             kind,
		patientID:        patientID,
		professionalName: professionalName,
		expires:          time.Now().Add(pdfTokenTTL),
	}
	return token
}

// createReportRange cria um token para um relatório sem paciente associado
// (ex: consumo de estoque), carregando o intervalo de datas do relatório.
func (s *pdfTokenStore) createReportRange(kind pdfTokenKind, from, to string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evictExpiredLocked()
	token := uuid.NewString()
	s.tokens[token] = pdfToken{
		kind:    kind,
		from:    from,
		to:      to,
		expires: time.Now().Add(pdfTokenTTL),
	}
	return token
}

// consume retorna e remove o token — uso único, então o link não pode ser
// reaberto ou compartilhado depois do primeiro acesso.
func (s *pdfTokenStore) consume(token string) (pdfToken, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tokens[token]
	delete(s.tokens, token)
	if !ok || time.Now().After(t.expires) {
		return pdfToken{}, false
	}
	return t, true
}

func (s *pdfTokenStore) evictExpiredLocked() {
	now := time.Now()
	for k, v := range s.tokens {
		if now.After(v.expires) {
			delete(s.tokens, k)
		}
	}
}

// respondPDFLink decide como entregar o link do PDF ao cliente que acabou
// de pedir para abri-lo (rota autenticada de "open"). Quando o pedido vem da
// própria janela desktop (loopback — é assim que ela navega, ver
// httpapi.BootstrapHandler), abrimos o navegador nativo direto do backend,
// porque a WebView não expõe a ponte JS do Wails nessas páginas (ver
// App.OpenURL). Quando vem de outro computador na rede local, devolvemos a
// URL para o próprio navegador do cliente abrir — ali não há essa limitação.
func (h *Handler) respondPDFLink(w http.ResponseWriter, r *http.Request, token string) {
	h.respondDownloadLink(w, r, "/api/pdf-view/"+token)
}

// respondDownloadLink generaliza respondPDFLink para qualquer rota pública
// de download por token de uso único (PDFs e também o backup, ver
// pdfTokenBackup).
func (h *Handler) respondDownloadLink(w http.ResponseWriter, r *http.Request, path string) {
	if h.deps.OpenURL != nil && isLoopback(r.RemoteAddr) {
		fullURL := fmt.Sprintf("http://127.0.0.1:%d%s", h.deps.NetworkPort, path)
		h.deps.OpenURL(fullURL)
		writeJSON(w, http.StatusOK, map[string]bool{"opened": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": path})
}

func isLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
