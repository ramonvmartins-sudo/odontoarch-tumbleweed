package whatsapp

import (
	"bytes"
	"context"
	"log"
	"os"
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
	return &sidecar{binaryPath: exe, available: true}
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
