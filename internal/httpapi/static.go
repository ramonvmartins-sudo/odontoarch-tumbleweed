package httpapi

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"time"
)

// newSPAFileServer serve os arquivos estáticos do build do frontend e, para
// qualquer caminho que não corresponda a um arquivo real, devolve
// index.html — necessário para rotas do lado do cliente (ex: /pacientes/123).
//
// index.html nunca pode ser cacheado: go:embed não preserva mtimes reais (todo
// arquivo embutido tem ModTime zero), então sem um Cache-Control explícito o
// WebKitGTK/WebView2 aplica cache heurístico baseado nesse "Last-Modified" do
// ano 1 e trata o arquivo como válido por tempo praticamente infinito — depois
// de um rebuild, a engine continua servindo o index.html antigo (que referencia
// um bundle JS com hash antigo, já removido do binário novo), e a tela para de
// renderizar até alguém limpar o cache manualmente. Os demais assets
// (/assets/*.js, *.css) já são content-hashed pelo Vite — nome muda a cada
// build — então esses sim podem (e devem) ser cacheados livremente.
//
// index.html é servido via um handler dedicado (serveIndex), não por
// http.FileServer: o net/http padrão redireciona (301) qualquer request cujo
// URL.Path termine em "/index.html" de volta para "/" (pra evitar URLs
// duplicadas apontando pro mesmo conteúdo) — como o fallback de SPA precisa
// justamente reescrever o path pra "/index.html" antes de servir, isso criava
// um loop infinito de redirecionamento logo na primeira requisição ("/" →
// serve index.html com Path reescrito → 301 de volta pra "/" → repete).
func newSPAFileServer(assets fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(assets))

	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		f, err := assets.Open("index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		content, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(content))
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			serveIndex(w, r)
			return
		}

		if _, err := assets.Open(path[1:]); err != nil {
			serveIndex(w, r)
			return
		}

		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		fileServer.ServeHTTP(w, r)
	})
}
