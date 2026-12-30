package whatsapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Com SIDECAR_FALSO definido, o binário de teste faz o papel do sidecar:
// "dorme" fica rodando até ser morto; "falha" sai com status 1.
func TestMain(m *testing.M) {
	switch os.Getenv("SIDECAR_FALSO") {
	case "dorme":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "falha":
		os.Exit(1)
	case "escuta":
		// Faz o papel de um sidecar que sobrou de um crash: segura a porta.
		ln, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("SIDECAR_PORTA"))
		if err != nil {
			os.Exit(2)
		}
		defer ln.Close()
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func capturaLog(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return buf
}

func sidecarFalso(t *testing.T, modo string) *sidecar {
	t.Helper()
	t.Setenv("SIDECAR_FALSO", modo)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &sidecar{binaryPath: exe, available: true, port: portaLivre(t)}
}

func portaLivre(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func esperaSubir(t *testing.T, s *sidecar, buf *syncBuffer) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.mu.Lock()
		started := s.cmd != nil && s.cmd.Process != nil
		s.mu.Unlock()
		if started {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("sidecar falso não subiu:\n%s", buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func rodaLoop(s *sidecar) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		s.runLoop(context.Background())
		close(done)
	}()
	return done
}

func esperaFim(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("runLoop não terminou depois do stop()")
	}
}

func TestSidecarStopNaoLogaErro(t *testing.T) {
	buf := capturaLog(t)
	s := sidecarFalso(t, "dorme")
	done := rodaLoop(s)

	deadline := time.Now().Add(10 * time.Second)
	for {
		s.mu.Lock()
		started := s.cmd != nil && s.cmd.Process != nil
		s.mu.Unlock()
		if started {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sidecar falso não subiu")
		}
		time.Sleep(20 * time.Millisecond)
	}

	s.stop()
	esperaFim(t, done)

	if out := buf.String(); strings.Contains(out, "erro") || strings.Contains(out, "reiniciando") {
		t.Fatalf("parada pedida pelo app não deveria ir para o log como erro:\n%s", out)
	}
}

func TestSidecarQuedaSozinhoLogaErro(t *testing.T) {
	buf := capturaLog(t)
	s := sidecarFalso(t, "falha")
	done := rodaLoop(s)

	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(buf.String(), "reiniciando sidecar") {
		if time.Now().After(deadline) {
			t.Fatalf("queda do sidecar não foi registrada:\n%s", buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.stop()
	esperaFim(t, done)

	if !strings.Contains(buf.String(), "whatsapp: sidecar encerrou com erro: exit status 1") {
		t.Fatalf("queda inesperada deveria ir para o log como erro:\n%s", buf.String())
	}
}

func TestFindOrphanSidecars(t *testing.T) {
	procs := []procInfo{
		{PID: 1, PPID: 0, Name: "init"},
		{PID: 100, PPID: 1, Name: "odontoarch"},                    // app vivo (outra janela)
		{PID: 101, PPID: 100, Name: "odontoarch-whatsapp-sidecar"}, // filho do app vivo
		{PID: 200, PPID: 1, Name: "odontoarch-whatsapp-sidecar"},   // pai morreu: órfão
		{PID: 300, PPID: 999, Name: "odontoarch-whatsapp-sidecar"}, // pai não existe mais: órfão
		{PID: 400, PPID: 50, Name: "odontoarch-whatsapp-sidecar"},  // número do pai reusado por outro programa: órfão
		{PID: 50, PPID: 1, Name: "chrome"},
		{PID: 500, PPID: 1, Name: "node"},                          // outro programa: nunca
		{PID: 600, PPID: 700, Name: "odontoarch-whatsapp-sidecar"}, // filho desta execução
		{PID: 700, PPID: 1, Name: "odontoarch"},
		{PID: 800, PPID: 1, Name: "odontoarch-whatsapp-sidecar.old"}, // rodando do arquivo renomeado: órfão
	}
	got := findOrphanSidecars(procs, "odontoarch-whatsapp-sidecar", "odontoarch", 700)
	var pids []int
	for _, p := range got {
		pids = append(pids, p.PID)
	}
	if fmt.Sprint(pids) != "[200 300 400 800]" {
		t.Fatalf("órfãos errados: %v", pids)
	}
}

func TestNextRetryDelay(t *testing.T) {
	d := sidecarRetryMin
	for i := 0; i < 20; i++ {
		d = nextRetryDelay(d)
	}
	if d != sidecarRetryMax {
		t.Fatalf("atraso deveria parar no teto %s, ficou %s", sidecarRetryMax, d)
	}
}

// Porta ocupada por outro programa: não sobe o Node (que sairia com
// EADDRINUSE), avisa uma vez no log e encerra rápido no stop().
func TestSidecarPortaOcupadaNaoSobe(t *testing.T) {
	buf := capturaLog(t)
	s := sidecarFalso(t, "dorme")
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.port))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	done := rodaLoop(s)
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(buf.String(), "ocupada por outro programa") {
		if time.Now().After(deadline) {
			t.Fatalf("porta ocupada não foi registrada:\n%s", buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.mu.Lock()
	started := s.cmd != nil
	s.mu.Unlock()
	if started {
		t.Fatal("não deveria subir o sidecar com a porta ocupada")
	}
	s.stop()
	esperaFim(t, done)
	if n := strings.Count(buf.String(), "ocupada por outro programa"); n != 1 {
		t.Fatalf("aviso de porta ocupada deveria sair uma vez, saiu %d:\n%s", n, buf.String())
	}
}

// Um sidecar que sobrou de um crash (pai morto) segurando a porta é
// encerrado, e o novo sobe no lugar.
func TestSidecarOrfaoEncerradoAntesDeSubir(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("teste do órfão usa /bin/sh e /proc")
	}
	buf := capturaLog(t)
	s := sidecarFalso(t, "dorme")

	// sh sobe o "sidecar antigo" em segundo plano e sai: o filho fica sem
	// o pai, como depois de um crash do app.
	sh := exec.Command("/bin/sh", "-c", `"$0" >/dev/null 2>&1 &`, s.binaryPath)
	sh.Env = append(os.Environ(), "SIDECAR_FALSO=escuta", fmt.Sprintf("SIDECAR_PORTA=%d", s.port))
	if err := sh.Run(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for portFree(s.port) {
		if time.Now().After(deadline) {
			t.Fatal("sidecar antigo não segurou a porta")
		}
		time.Sleep(20 * time.Millisecond)
	}

	done := rodaLoop(s)
	esperaSubir(t, s, buf)
	s.stop()
	esperaFim(t, done)

	out := buf.String()
	if !strings.Contains(out, "encerrei o sidecar antigo") {
		t.Fatalf("sidecar antigo deveria ter sido encerrado:\n%s", out)
	}
	if strings.Contains(out, "ocupada por outro programa") {
		t.Fatalf("depois de encerrar o antigo, a porta não deveria ficar ocupada:\n%s", out)
	}
}

// "Reiniciar serviço": derruba o sidecar no ar e sobe outro na hora, sem
// registrar a queda como erro.
func TestSidecarRestartSobeDeNovo(t *testing.T) {
	buf := capturaLog(t)
	s := sidecarFalso(t, "dorme")
	done := rodaLoop(s)
	esperaSubir(t, s, buf)
	s.mu.Lock()
	primeiro := s.cmd.Process.Pid
	s.mu.Unlock()

	if err := s.restart(false); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.mu.Lock()
		pid := 0
		if s.cmd != nil && s.cmd.Process != nil && s.running {
			pid = s.cmd.Process.Pid
		}
		s.mu.Unlock()
		if pid != 0 && pid != primeiro {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sidecar não subiu de novo depois do restart:\n%s", buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.stop()
	esperaFim(t, done)
	out := buf.String()
	if !strings.Contains(out, "reiniciado a pedido") || strings.Contains(out, "encerrou com erro") {
		t.Fatalf("restart pedido não deveria ir para o log como erro:\n%s", out)
	}
}

// "Desconectar e gerar novo QR" com o sidecar fora do ar: apaga a sessão
// salva antes de subir de novo, e a espera entre tentativas é interrompida.
func TestSidecarRestartApagaSessao(t *testing.T) {
	buf := capturaLog(t)
	s := sidecarFalso(t, "falha")
	s.sessionDir = t.TempDir()
	if err := os.WriteFile(s.sessionDir+"/creds.json", []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := rodaLoop(s)
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(buf.String(), "reiniciando sidecar") {
		if time.Now().After(deadline) {
			t.Fatalf("queda não registrada:\n%s", buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := s.restart(true); err != nil {
		t.Fatal(err)
	}
	for !strings.Contains(buf.String(), "sessão salva apagada") {
		if time.Now().After(deadline) {
			t.Fatalf("sessão não foi apagada a tempo (antes do atraso de 3s acabar?):\n%s", buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.stop()
	esperaFim(t, done)
	if _, err := os.Stat(s.sessionDir + "/creds.json"); !os.IsNotExist(err) {
		t.Fatalf("creds.json deveria ter sido apagado (err=%v)", err)
	}
}

func TestOfflineReason(t *testing.T) {
	s := &sidecar{port: 8421, portBusy: true}
	if r := s.offlineReason(nil); !strings.Contains(r, "ocupada por outro programa") {
		t.Fatalf("motivo da porta ocupada: %q", r)
	}
	s = &sidecar{lastExitErr: "exit status 1"}
	if r := s.offlineReason(nil); !strings.Contains(r, "parou (exit status 1)") {
		t.Fatalf("motivo da queda: %q", r)
	}
}

// Recusa do envio pelo sidecar vira SidecarError com a mensagem dele, para
// a tela mostrar "O número ... não tem WhatsApp." em vez de erro 500.
func TestPostJSONRecusaViraSidecarError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"O número 5531983215023 não tem WhatsApp."}`))
	}))
	defer srv.Close()
	s := &sidecar{available: true, httpClient: srv.Client(), baseURL: srv.URL}
	err := s.postJSON("/messages/send", map[string]string{"to": "x"}, nil)
	var scErr *SidecarError
	if !errors.As(fmt.Errorf("enviar mensagem: %w", err), &scErr) || !scErr.Rejected() || scErr.Status != 422 {
		t.Fatalf("esperava SidecarError 422, veio %#v", err)
	}
	if scErr.Message != "O número 5531983215023 não tem WhatsApp." {
		t.Fatalf("mensagem: %q", scErr.Message)
	}
}

// Pausa para trocar o executável: derruba o sidecar, não sobe outro até
// retomar, e retomar sobe na hora.
func TestSidecarPausaERetoma(t *testing.T) {
	buf := capturaLog(t)
	s := sidecarFalso(t, "dorme")
	done := rodaLoop(s)
	esperaSubir(t, s, buf)

	if err := s.pause(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if running {
		t.Fatal("não deveria subir o sidecar em pausa")
	}
	s.resume()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.mu.Lock()
		running = s.running
		s.mu.Unlock()
		if running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("não subiu depois de retomar:\n%s", buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.stop()
	esperaFim(t, done)
}
