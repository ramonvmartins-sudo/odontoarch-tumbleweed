package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsLoopback(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:54321": true,
		"[::1]:54321":     true,
		"192.168.0.42:80": false,
		"not-an-addr":     false,
	}
	for addr, want := range cases {
		if got := isLoopback(addr); got != want {
			t.Errorf("isLoopback(%q) = %v, want %v", addr, got, want)
		}
	}
}

// respondPDFLink decide, com base na origem do pedido, se abre o navegador
// direto do backend (janela desktop, sempre loopback) ou devolve a URL para
// o próprio cliente abrir (acesso de outro computador na rede local). Isso é
// verificado aqui com um OpenURL simulado — chamar o de verdade dispararia
// o navegador do sistema também durante os testes.
func TestRespondPDFLinkLoopbackOpensServerSide(t *testing.T) {
	var openedURL string
	h := &Handler{deps: Deps{NetworkPort: 8420, OpenURL: func(url string) { openedURL = url }}}

	req := httptest.NewRequest("POST", "/api/patients/p1/prontuario-pdf/open", nil)
	req.RemoteAddr = "127.0.0.1:55555"
	rec := httptest.NewRecorder()

	h.respondPDFLink(rec, req, "tok-123")

	if openedURL != "http://127.0.0.1:8420/api/pdf-view/tok-123" {
		t.Errorf("OpenURL chamado com %q, esperado a URL completa do pdf-view", openedURL)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"opened":true`) {
		t.Errorf("resposta = %s, esperado opened:true", body)
	}
}

func TestRespondPDFLinkLANReturnsURL(t *testing.T) {
	called := false
	h := &Handler{deps: Deps{NetworkPort: 8420, OpenURL: func(string) { called = true }}}

	req := httptest.NewRequest("POST", "/api/patients/p1/prontuario-pdf/open", nil)
	req.RemoteAddr = "192.168.0.42:55555"
	rec := httptest.NewRecorder()

	h.respondPDFLink(rec, req, "tok-456")

	if called {
		t.Errorf("OpenURL não deveria ser chamado para um cliente remoto na LAN")
	}
	if body := rec.Body.String(); !strings.Contains(body, `/api/pdf-view/tok-456`) {
		t.Errorf("resposta = %s, esperado a URL do pdf-view para o cliente abrir", body)
	}
}
