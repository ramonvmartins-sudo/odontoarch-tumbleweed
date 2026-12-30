package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLatestSameMajor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"versions":{
			"6.7.24":{},
			"7.0.0-rc14":{},
			"7.2.4":{},
			"7.3.1":{},
			"7.3.2":{"deprecated":"quebrada"},
			"7.10.0-beta":{},
			"8.0.0":{}
		}}`))
	}))
	defer srv.Close()
	orig := npmRegistry
	npmRegistry = srv.URL
	t.Cleanup(func() { npmRegistry = orig })

	got, err := latestSameMajor(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if got != "7.3.1" {
		t.Fatalf("esperava 7.3.1 (mesma major, estável, não obsoleta), veio %s", got)
	}
	if _, err := latestSameMajor(context.Background(), 9); err == nil {
		t.Fatal("major sem versões deveria dar erro")
	}
}

type fakeHooks struct {
	paused, resumed int
	state           func() string
}

func (f *fakeHooks) hooks(path string) *WhatsAppHooks {
	return &WhatsAppHooks{
		SidecarPath: func() string { return path },
		Pause:       func() error { f.paused++; return nil },
		Resume:      func() { f.resumed++ },
		State:       func() string { return f.state() },
	}
}

func TestSwapInEBack(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "sidecar")
	newBin := filepath.Join(dir, "novo")
	os.WriteFile(dst, []byte("atual"), 0o755)
	os.WriteFile(dst+".anterior", []byte("muito-antigo"), 0o755)
	os.WriteFile(newBin, []byte("novo"), 0o755)
	f := &fakeHooks{state: func() string { return "connected" }}
	h := f.hooks(dst)
	logf := func(string, ...any) {}

	if err := swapIn(h, dst, newBin, logf); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "novo" {
		t.Fatalf("dst = %q", got)
	}
	if got, _ := os.ReadFile(dst + ".anterior"); string(got) != "atual" {
		t.Fatalf(".anterior = %q", got)
	}
	if err := swapBack(h, dst, logf); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "atual" {
		t.Fatalf("depois de voltar, dst = %q", got)
	}
	if got, _ := os.ReadFile(dst + ".falhou"); string(got) != "novo" {
		t.Fatalf(".falhou = %q", got)
	}
	if f.paused != 2 || f.resumed != 2 {
		t.Fatalf("pausou %d e retomou %d vezes, esperava 2 e 2", f.paused, f.resumed)
	}
}

func TestRollbackTrocaOsDois(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "sidecar")
	os.WriteFile(dst, []byte("novo"), 0o755)
	os.WriteFile(dst+".anterior", []byte("atual"), 0o755)
	f := &fakeHooks{state: func() string { return "connected" }}
	s := NewService(nil, dir, dir)
	if _, err := s.rollbackLib(f.hooks(dst)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "atual" {
		t.Fatalf("dst = %q", got)
	}
	if got, _ := os.ReadFile(dst + ".anterior"); string(got) != "novo" {
		t.Fatalf(".anterior = %q (o trocado deveria ficar guardado)", got)
	}
}

func TestWaitHealthy(t *testing.T) {
	f := &fakeHooks{state: func() string { return "qr" }}
	h := f.hooks("x")
	if err := waitHealthy(h, false, 3*time.Second); err != nil {
		t.Fatalf("sem conexão antes, QR basta: %v", err)
	}
	err := waitHealthy(h, true, 3*time.Second)
	if err == nil || !strings.Contains(err.Error(), "não reconectou") {
		t.Fatalf("estava conectado: precisa reconectar, veio %v", err)
	}
}

func TestPinBaileysForBuild(t *testing.T) {
	data := t.TempDir()
	src := t.TempDir()
	sc := filepath.Join(src, "whatsapp-sidecar")
	os.MkdirAll(sc, 0o755)
	os.WriteFile(filepath.Join(sc, "package.json"), []byte(`{"dependencies":{"@whiskeysockets/baileys":"^7.3.1","pino":"^9"}}`), 0o644)
	os.WriteFile(filepath.Join(sc, "package-lock.json"), []byte(`{"packages":{"node_modules/@whiskeysockets/baileys":{"version":"7.3.1"}}}`), 0o644)
	s := NewService(nil, data, data)
	logf := func(string, ...any) {}

	// Sem estado salvo: não mexe.
	s.pinBaileysForBuild(src, logf)
	if b, _ := os.ReadFile(filepath.Join(sc, "package.json")); !strings.Contains(string(b), "^7.3.1") {
		t.Fatalf("não deveria mudar sem estado: %s", b)
	}
	// Botão instalou 7.4.0: a atualização do app mantém.
	s.writeLibState(libState{Version: "7.4.0"})
	s.pinBaileysForBuild(src, logf)
	if b, _ := os.ReadFile(filepath.Join(sc, "package.json")); !strings.Contains(string(b), `"7.4.0"`) {
		t.Fatalf("deveria fixar 7.4.0: %s", b)
	}
	// Versão do app com major nova: não força a antiga.
	os.WriteFile(filepath.Join(sc, "package.json"), []byte(`{"dependencies":{"@whiskeysockets/baileys":"^8.0.0"}}`), 0o644)
	os.WriteFile(filepath.Join(sc, "package-lock.json"), []byte(`{"packages":{"node_modules/@whiskeysockets/baileys":{"version":"8.0.0"}}}`), 0o644)
	s.pinBaileysForBuild(src, logf)
	if b, _ := os.ReadFile(filepath.Join(sc, "package.json")); !strings.Contains(string(b), "^8.0.0") {
		t.Fatalf("major nova do app não deveria ser trocada: %s", b)
	}
}
