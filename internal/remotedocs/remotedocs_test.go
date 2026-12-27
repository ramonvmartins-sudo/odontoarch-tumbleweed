package remotedocs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"odontoarch/internal/db"
	"odontoarch/internal/documents"
)

// pdfMinimo tem a assinatura de PDF que documents.Upload exige.
var pdfMinimo = []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")

type fakeServer struct {
	mu      sync.Mutex
	docs    map[string][]byte
	meta    map[string]remoteDoc
	deleted []string
}

func (f *fakeServer) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer chave-teste" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/documentos":
			list := []remoteDoc{}
			for _, m := range f.meta {
				list = append(list, m)
			}
			json.NewEncoder(w).Encode(map[string]any{"documentos": list})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/arquivo"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/documentos/"), "/arquivo")
			w.Write(f.docs[id])
		case r.Method == http.MethodDelete:
			id := strings.TrimPrefix(r.URL.Path, "/api/v1/documentos/")
			if r.URL.Query().Get("sha256") != f.meta[id].SHA256 {
				w.WriteHeader(http.StatusConflict)
				return
			}
			delete(f.docs, id)
			delete(f.meta, id)
			f.deleted = append(f.deleted, id)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func TestSyncAndConfirm(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	conn, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO patients (id, name, birth_date) VALUES ('p1', 'José da Conceição', '1980-03-04'),
		('p2', 'Ana Lima', '1990-01-01'), ('p3', 'Ana Lima', '1990-01-01')`); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(pdfMinimo)
	hash := hex.EncodeToString(sum[:])
	fs := &fakeServer{
		docs: map[string][]byte{"d1": pdfMinimo, "d2": pdfMinimo, "d3": pdfMinimo},
		meta: map[string]remoteDoc{
			"d1": {ID: "d1", PatientName: "  jose DA conceicao ", BirthDate: "1980-03-04", FileName: "panoramica.pdf", SHA256: hash},
			"d2": {ID: "d2", PatientName: "Ana Lima", BirthDate: "1990-01-01", FileName: "x.pdf", SHA256: hash},
			"d3": {ID: "d3", PatientName: "Fulano", BirthDate: "2000-01-01", FileName: "y.pdf", SHA256: hash},
		},
	}
	srv := httptest.NewTLSServer(fs.handler(t))
	defer srv.Close()
	client = srv.Client()

	docsDir := t.TempDir()
	svc := NewService(conn, documents.NewService(conn, docsDir))
	if err := svc.setSetting(keyURL, srv.URL); err != nil {
		t.Fatal(err)
	}
	if err := svc.setSetting(keyToken, "chave-teste"); err != nil {
		t.Fatal(err)
	}

	if err := svc.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	st, err := svc.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Pending) != 1 || st.Pending[0].PatientID != "p1" {
		t.Fatalf("pendentes = %+v, esperado só o d1 do p1", st.Pending)
	}
	if len(st.Unmatched) != 2 {
		t.Fatalf("sem paciente = %+v, esperado d2 (duplicado) e d3 (inexistente)", st.Unmatched)
	}

	// Sincronizar de novo não pode baixar o d1 outra vez.
	if err := svc.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	docs, _ := documents.NewService(conn, docsDir).List("p1")
	if len(docs) != 1 {
		t.Fatalf("p1 tem %d documentos, esperado 1", len(docs))
	}

	// Cópia local corrompida: não apaga do servidor.
	path := documents.NewService(conn, docsDir).FullPath(docs[0])
	orig, _ := os.ReadFile(path)
	os.WriteFile(path, []byte("estragado"), 0o600)
	res := svc.Confirm(context.Background(), []string{"d1"})
	if res[0].Deleted || len(fs.deleted) != 0 {
		t.Fatalf("apagou do servidor com cópia local corrompida: %+v", res)
	}

	os.WriteFile(path, orig, 0o600)
	res = svc.Confirm(context.Background(), []string{"d1"})
	if !res[0].Deleted || len(fs.deleted) != 1 {
		t.Fatalf("confirmação falhou: %+v", res)
	}
	st, _ = svc.State()
	if len(st.Pending) != 0 {
		t.Fatalf("ainda há pendentes depois de confirmar: %+v", st.Pending)
	}
}

func TestNormalizeName(t *testing.T) {
	if normalizeName("  JOSÉ   da Conceição") != normalizeName("jose da conceicao") {
		t.Fatal("normalização não ignora acento/caixa/espaço")
	}
}
