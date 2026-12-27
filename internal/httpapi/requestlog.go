package httpapi

import (
	"log"
	"net/http"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Flush repassa para o ResponseWriter original quando ele suporta (SSE,
// downloads longos).
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// WithRequestLog registra no log as requisições da API que deram erro
// (status >= 400, exceto 401 de sessão expirada, que é rotina) ou que
// demoraram mais de 3 segundos. Só o método e o caminho vão pro log: a
// query string fica de fora porque pode ter termo de busca com nome de
// paciente. O corpo da requisição nunca é registrado.
func WithRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		elapsed := time.Since(start)
		if (rec.status >= 400 && rec.status != http.StatusUnauthorized) || elapsed > 3*time.Second {
			log.Printf("http: %s %s -> %d em %s", r.Method, r.URL.Path, rec.status, elapsed.Round(time.Millisecond))
		}
	})
}
