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
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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

	// port é a porta local do sidecar; zero significa sidecarPort. Só os
	// testes mudam, para não depender da 8421 livre na máquina.
	port int

	mu      sync.Mutex
	cmd     *exec.Cmd
	stopped bool
	stopCh  chan struct{}
}

// Atrasos entre tentativas de subir o sidecar. Uma queda logo depois de
// subir (ou a porta ocupada) dobra o atraso até o teto, para não encher o
// log a cada 3s; um sidecar que rodou um bom tempo volta ao atraso mínimo.
const (
	sidecarRetryMin   = 3 * time.Second
	sidecarRetryMax   = 5 * time.Minute
	sidecarStableTime = 30 * time.Second
)

func (s *sidecar) listenPort() int {
	if s.port != 0 {
		return s.port
	}
	return sidecarPort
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
		port:       sidecarPort,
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
	delay := sidecarRetryMin
	portBusyLogged := false
	for {
		if s.isStopped() || ctx.Err() != nil {
			return
		}

		// Se a porta já está ocupada, o Node sai na hora com EADDRINUSE.
		// O caso típico é o sidecar de uma execução anterior do app que
		// fechou de repente (crash) e deixou o filho vivo: esse é encerrado
		// aqui. Se a porta continuar ocupada (outro programa), não sobe o
		// Node e tenta de novo mais tarde, com um aviso só no log.
		if !portFree(s.listenPort()) {
			s.killOrphanSidecars()
			if !waitPortFree(s.listenPort(), 3*time.Second) {
				if !portBusyLogged {
					log.Printf("whatsapp: porta 127.0.0.1:%d ocupada por outro programa; o WhatsApp fica desligado até ela liberar (nova tentativa em %s, depois a cada até %s)", s.listenPort(), delay, sidecarRetryMax)
					portBusyLogged = true
				}
				if !s.sleep(ctx, delay) {
					return
				}
				delay = nextRetryDelay(delay)
				continue
			}
		}
		if portBusyLogged {
			log.Printf("whatsapp: porta 127.0.0.1:%d liberada, subindo o sidecar", s.listenPort())
			portBusyLogged = false
		}

		started := time.Now()
		err := s.runOnce(ctx)

		// Parada pedida pelo app (stop() mata o processo ao fechar, ou o
		// contexto foi cancelado): o "exit status 1" que vem daí é esperado
		// e não vai para o log como erro.
		if s.isStopped() || ctx.Err() != nil {
			return
		}

		if err != nil {
			log.Printf("whatsapp: sidecar encerrou com erro: %v", err)
		}

		if time.Since(started) >= sidecarStableTime {
			delay = sidecarRetryMin
		}
		log.Printf("whatsapp: reiniciando sidecar em %s", delay)
		if !s.sleep(ctx, delay) {
			return
		}
		delay = nextRetryDelay(delay)
	}
}

func nextRetryDelay(d time.Duration) time.Duration {
	d *= 2
	if d > sidecarRetryMax {
		return sidecarRetryMax
	}
	return d
}

func (s *sidecar) isStopped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped
}

func (s *sidecar) stopChan() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopCh == nil {
		s.stopCh = make(chan struct{})
		if s.stopped {
			close(s.stopCh)
		}
	}
	return s.stopCh
}

// sleep espera d, mas volta antes se o app pedir a parada. Devolve false
// quando é para encerrar o loop.
func (s *sidecar) sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return !s.isStopped() && ctx.Err() == nil
	case <-ctx.Done():
		return false
	case <-s.stopChan():
		return false
	}
}

// portFree diz se dá para escutar na porta do sidecar agora.
func portFree(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func waitPortFree(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if portFree(port) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// procInfo é um processo da máquina, do jeito que listProcesses devolve.
// Name é só o nome do executável, sem a pasta.
type procInfo struct {
	PID  int
	PPID int
	Name string
}

// findOrphanSidecars escolhe, entre os processos da máquina, os sidecars do
// OdontoArch que ficaram sem o app: o pai morreu (ou o número dele já é de
// outro programa). Sidecars cujo pai é um OdontoArch vivo, inclusive outra
// janela do app, nunca entram.
func findOrphanSidecars(procs []procInfo, sidecarName, appName string, selfPID int) []procInfo {
	byPID := make(map[int]procInfo, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
	}
	var orphans []procInfo
	for _, p := range procs {
		if p.PID == selfPID || !isSidecarName(p.Name, sidecarName) {
			continue
		}
		if p.PPID == selfPID {
			continue
		}
		if parent, ok := byPID[p.PPID]; ok && appName != "" && sameExeName(parent.Name, appName) {
			continue
		}
		orphans = append(orphans, p)
	}
	return orphans
}

// isSidecarName aceita também o nome que o atualizador dá ao executável
// antigo (.old, .old-<data>), caso o sistema mostre o nome atual do arquivo.
func isSidecarName(name, sidecarName string) bool {
	if sameExeName(name, sidecarName) || sameExeName(name, sidecarName+".old") {
		return true
	}
	prefix := sidecarName + ".old-"
	return len(name) > len(prefix) && sameExeName(name[:len(prefix)], prefix)
}

func sameExeName(a, b string) bool {
	a = strings.TrimSuffix(a, " (deleted)")
	b = strings.TrimSuffix(b, " (deleted)")
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// killOrphanSidecars encerra sidecars deixados por uma execução do app que
// fechou de repente. Qualquer erro só vai para o log.
func (s *sidecar) killOrphanSidecars() {
	procs, err := listProcesses()
	if err != nil {
		log.Printf("whatsapp: não consegui listar os processos para achar sidecar antigo: %v", err)
		return
	}
	appName := ""
	if exe, err := os.Executable(); err == nil {
		appName = filepath.Base(exe)
	}
	for _, p := range findOrphanSidecars(procs, filepath.Base(s.binaryPath), appName, os.Getpid()) {
		if err := killPID(p.PID); err != nil {
			log.Printf("whatsapp: não consegui encerrar o sidecar antigo (pid %d): %v", p.PID, err)
			continue
		}
		log.Printf("whatsapp: encerrei o sidecar antigo (pid %d) que ficou de uma execução anterior do app", p.PID)
	}
}

func (s *sidecar) runOnce(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, s.binaryPath,
		"--port", fmt.Sprintf("%d", s.listenPort()),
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
	// O sidecar morre junto com o app, mesmo se o app fechar de repente
	// (no Windows, pelo job object; no Linux, pelo Pdeathsig de hideWindow).
	bindToParent(cmd)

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
	if s.stopCh != nil {
		select {
		case <-s.stopCh:
		default:
			close(s.stopCh)
		}
	}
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
