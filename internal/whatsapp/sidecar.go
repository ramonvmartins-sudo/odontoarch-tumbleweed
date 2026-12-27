package whatsapp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// sidecarPort é fixo (só loopback, nunca exposto na LAN) — não há motivo
// para descoberta dinâmica de porta num processo que só o próprio app fala
// com ele.
const sidecarPort = 8421

var sidecarBinaryName = func() string {
	if runtime.GOOS == "windows" {
		return "odontoarch-whatsapp-sidecar.exe"
	}
	return "odontoarch-whatsapp-sidecar"
}()

// sidecar gerencia o ciclo de vida do processo Node (Baileys) e expõe um
// cliente HTTP para as rotas locais dele. Se o binário não for encontrado
// (ex: `wails dev` sem ter rodado o build do sidecar), toda a feature vira
// no-op com log claro — mesma filosofia do CalDAV quando desabilitado
// (internal/calendarsync/service.go).
type sidecar struct {
	binaryPath string
	available  bool

	sessionDir string
	mediaDir   string
	webhookURL string
	token      string

	httpClient *http.Client
	baseURL    string

	mu      sync.Mutex
	cmd     *exec.Cmd
	stopped bool
}

func newSidecar(sessionDir, mediaDir string, networkPort int) *sidecar {
	token := generateToken()
	binaryPath, available := locateSidecarBinary()
	if !available {
		log.Printf("whatsapp: binário do sidecar (%s) não encontrado — feature de WhatsApp desabilitada nesta execução", sidecarBinaryName)
	}
	return &sidecar{
		binaryPath: binaryPath,
		available:  available,
		sessionDir: sessionDir,
		mediaDir:   mediaDir,
		webhookURL: fmt.Sprintf("http://127.0.0.1:%d/api/whatsapp/webhook", networkPort),
		token:      token,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    fmt.Sprintf("http://127.0.0.1:%d", sidecarPort),
	}
}

func generateToken() string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		// extremamente improvável (rand.Read só falha em condições
		// catastróficas do SO) — um token previsível ainda é melhor do que
		// travar o app inteiro por causa do sidecar.
		return "fallback-token-insegura"
	}
	return hex.EncodeToString(buf)
}

func locateSidecarBinary() (string, bool) {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), sidecarBinaryName)
		if fileExists(candidate) {
			return candidate, true
		}
	}

	// Fallback de desenvolvimento (`wails dev`/`go run`, sem AppImage): o
	// binário do sidecar fica em whatsapp-sidecar/dist relativo à raiz do
	// repo, buscado a partir do diretório de trabalho atual e de alguns
	// níveis acima dele.
	for _, rel := range []string{
		"whatsapp-sidecar/dist/" + sidecarBinaryName,
		"../whatsapp-sidecar/dist/" + sidecarBinaryName,
		"../../whatsapp-sidecar/dist/" + sidecarBinaryName,
	} {
		if fileExists(rel) {
			abs, err := filepath.Abs(rel)
			if err == nil {
				return abs, true
			}
		}
	}
	return "", false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// start sobe o processo do sidecar e o mantém vivo: se ele cair sozinho
// (crash, sinal, etc.) e o app não tiver pedido a parada, é reiniciado
// depois de um pequeno atraso. Nunca bloqueia nem derruba o app — mesma
// postura dos jobs periódicos de main.go.
func (s *sidecar) start(ctx context.Context) {
	if !s.available {
		return
	}
	go s.runLoop(ctx)
}

func (s *sidecar) runLoop(ctx context.Context) {
	for {
		s.mu.Lock()
		if s.stopped {
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()

		err := s.runOnce(ctx)

		// Parada pedida pelo app (stop() mata o processo ao fechar, ou o
		// contexto foi cancelado): o "exit status 1" que vem daí é esperado
		// e não vai para o log como erro.
		s.mu.Lock()
		stopped := s.stopped
		s.mu.Unlock()
		if stopped || ctx.Err() != nil {
			return
		}

		if err != nil {
			log.Printf("whatsapp: sidecar encerrou com erro: %v", err)
		}

		log.Printf("whatsapp: reiniciando sidecar em 3s")
		time.Sleep(3 * time.Second)
	}
}

func (s *sidecar) runOnce(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, s.binaryPath,
		"--port", fmt.Sprintf("%d", sidecarPort),
		"--session-dir", s.sessionDir,
		"--media-dir", s.mediaDir,
		"--webhook-url", s.webhookURL,
		"--webhook-token", s.token,
	)
	hideWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}

	go logLines("whatsapp-sidecar", stdout)
	go logLines("whatsapp-sidecar", stderr)

	if err := cmd.Start(); err != nil {
		return err
	}

	s.mu.Lock()
	s.cmd = cmd
	s.mu.Unlock()

	return cmd.Wait()
}

func logLines(prefix string, r interface{ Read([]byte) (int, error) }) {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)
	for scanner.Scan() {
		log.Printf("%s: %s", prefix, scanner.Text())
	}
}

// stop encerra o processo do sidecar (chamado no shutdown do app).
func (s *sidecar) stop() {
	s.mu.Lock()
	s.stopped = true
	cmd := s.cmd
	s.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// --- cliente HTTP para as rotas locais do sidecar ---

func (s *sidecar) getJSON(path string, out interface{}) error {
	if !s.available {
		return ErrUnavailable
	}
	resp, err := s.httpClient.Get(s.baseURL + path)
	if err != nil {
		return fmt.Errorf("chamar sidecar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sidecar respondeu %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (s *sidecar) postJSON(path string, in interface{}, out interface{}) error {
	if !s.available {
		return ErrUnavailable
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, s.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("chamar sidecar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&errBody)
		if errBody.Error != "" {
			return fmt.Errorf("%s", errBody.Error)
		}
		return fmt.Errorf("sidecar respondeu %d", resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
