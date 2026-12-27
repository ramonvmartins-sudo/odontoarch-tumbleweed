package httpapi

import (
	"fmt"
	"net/http"
)

// BootstrapHandler é o único conteúdo servido pela janela nativa do Wails
// através do seu esquema customizado (wails://). O WebKitGTK não persiste
// cookies definidos em respostas desse esquema customizado, então a sessão
// de login não funcionaria se o app inteiro rodasse por ali. Em vez disso,
// essa página apenas redireciona imediatamente para o servidor HTTP real
// (http://127.0.0.1:<porta>), o mesmo que outros computadores da rede local
// usam — a partir daí a janela se comporta como um navegador normal, com
// cookies/sessão funcionando de verdade.
func BootstrapHandler(port int) http.Handler {
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	html := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>OdontoArch</title>
<meta http-equiv="refresh" content="0; url=%s">
</head>
<body style="background:#1b2636">
<script>window.location.replace(%q);</script>
</body>
</html>`, url, url)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	})
}
