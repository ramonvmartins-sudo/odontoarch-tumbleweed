package whatsapp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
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

	// Estado para a tela explicar por que o WhatsApp não responde.
	running     bool      // processo do sidecar no ar agora
	portBusy    bool      // porta ocupada por outro programa
	lastExitErr string    // erro da última queda inesperada
	nextTry     time.Time // quando é a próxima tentativa de subir

	// restartCh acorda o loop na hora (botão "Reiniciar serviço");
	// restarting marca que a queda seguinte foi pedida; wipeSession apaga
	// a sessão salva antes de subir de novo ("gerar novo QR" com o sidecar
	// fora do ar).
	restartCh   chan struct{}
	restarting  bool
	wipeSession bool
	// paused segura o loop sem subir o sidecar (troca do executável pelo
	// botão de atualizar o Baileys).
	paused bool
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
		if s.isPaused() {
			if !s.sleep(ctx, time.Hour) {
				return
			}
			continue
		}

		// Se a porta já está ocupada, o Node sai na hora com EADDRINUSE.
		// O caso típico é o sidecar de uma execução anterior do app que
		// fechou de repente (crash) e deixou o filho vivo: esse é encerrado
		// aqui. Se a porta continuar ocupada (outro programa), não sobe o
		// Node e tenta de novo mais tarde, com um aviso só no log.
		s.maybeWipeSession()

		if !portFree(s.listenPort()) {
			s.killOrphanSidecars()
			if !waitPortFree(s.listenPort(), 3*time.Second) {
				s.setState(func() { s.portBusy = true; s.nextTry = time.Now().Add(delay) })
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
		s.setState(func() { s.portBusy = false })

		started := time.Now()
		err := s.runOnce(ctx)
		s.setState(func() { s.running = false })

		// Parada pedida pelo app (stop() mata o processo ao fechar, ou o
		// contexto foi cancelado): o "exit status 1" que vem daí é esperado
		// e não vai para o log como erro.
		if s.isStopped() || ctx.Err() != nil {
			return
		}

		s.mu.Lock()
		requested := s.restarting
		s.restarting = false
		s.mu.Unlock()
		if requested {
			log.Printf("whatsapp: sidecar reiniciado a pedido")
			delay = sidecarRetryMin
			continue
		}

		if err != nil {
			log.Printf("whatsapp: sidecar encerrou com erro: %v", err)
			s.setState(func() { s.lastExitErr = err.Error() })
		}

		if time.Since(started) >= sidecarStableTime {
			delay = sidecarRetryMin
		}
		s.setState(func() { s.nextTry = time.Now().Add(delay) })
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
	case <-s.wakeChan():
		return !s.isStopped() && ctx.Err() == nil
	}
}

func (s *sidecar) isPaused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// pause derruba o sidecar e impede que o loop suba outro até resume. Espera
// o processo terminar (no Windows, só então o .exe fica livre para trocar).
func (s *sidecar) pause(timeout time.Duration) error {
	if !s.available {
		return ErrUnavailable
	}
	s.mu.Lock()
	s.paused = true
	cmd := s.cmd
	if s.running && cmd != nil && cmd.Process != nil {
		s.restarting = true
		_ = cmd.Process.Kill()
	}
	s.mu.Unlock()
	deadline := time.Now().Add(timeout)
	for {
		s.mu.Lock()
		running := s.running
		s.mu.Unlock()
		if !running {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("o serviço do WhatsApp não parou a tempo")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// resume libera o loop e sobe o sidecar na hora.
func (s *sidecar) resume() {
	wake := s.wakeChan()
	s.mu.Lock()
	s.paused = false
	s.lastExitErr = ""
	s.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (s *sidecar) setState(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn()
}

func (s *sidecar) wakeChan() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.restartCh == nil {
		s.restartCh = make(chan struct{}, 1)
	}
	return s.restartCh
}

// restart derruba o processo do sidecar (se estiver no ar) e faz o loop
// subir de novo na hora, sem esperar o atraso entre tentativas.
func (s *sidecar) restart(wipeSession bool) error {
	if !s.available {
		return ErrUnavailable
	}
	wake := s.wakeChan()
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return errors.New("o app está fechando")
	}
	if wipeSession {
		s.wipeSession = true
	}
	cmd := s.cmd
	killed := false
	if s.running && cmd != nil && cmd.Process != nil {
		s.restarting = true
		killed = cmd.Process.Kill() == nil
	}
	s.lastExitErr = ""
	s.mu.Unlock()
	if !killed {
		// Fora do ar (esperando a próxima tentativa): acorda o loop agora.
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	return nil
}

// maybeWipeSession apaga a sessão salva do WhatsApp quando pedido, com o
// sidecar fora do ar (o próximo início gera QR novo).
func (s *sidecar) maybeWipeSession() {
	s.mu.Lock()
	wipe := s.wipeSession
	s.wipeSession = false
	s.mu.Unlock()
	if !wipe || s.sessionDir == "" {
		return
	}
	if err := os.RemoveAll(s.sessionDir); err != nil {
		log.Printf("whatsapp: não consegui apagar a sessão salva: %v", err)
		return
	}
	_ = os.MkdirAll(s.sessionDir, 0o700)
	log.Printf("whatsapp: sessão salva apagada; o próximo início gera QR novo")
}

// offlineReason explica, em português, por que o sidecar não respondeu.
func (s *sidecar) offlineReason(callErr error) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	wait := ""
	if d := time.Until(s.nextTry); d > 0 {
		wait = fmt.Sprintf(" Nova tentativa em %s.", d.Round(time.Second))
	}
	switch {
	case s.portBusy:
		return fmt.Sprintf("A porta 127.0.0.1:%d, usada pelo serviço do WhatsApp, está ocupada por outro programa.%s Reiniciar o computador costuma resolver.", s.listenPort(), wait)
	case s.running:
		return "O serviço do WhatsApp está iniciando ou não respondeu. Se continuar assim, use Reiniciar serviço."
	case s.lastExitErr != "":
		return fmt.Sprintf("O serviço do WhatsApp parou (%s).%s Os detalhes estão no log do dia.", s.lastExitErr, wait)
	default:
		return fmt.Sprintf("O serviço do WhatsApp não respondeu (%v).", callErr)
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
	s.running = true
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

// SidecarError é uma resposta de erro do sidecar, com a mensagem que ele
// preparou para a tela. Status 4xx/502 são recusas do envio (número sem
// WhatsApp, WhatsApp recusou), não falhas do app.
type SidecarError struct {
	Status  int
	Message string
}

func (e *SidecarError) Error() string { return e.Message }

// Rejected diz se é uma recusa a mostrar ao usuário como está.
func (e *SidecarError) Rejected() bool {
	return (e.Status >= 400 && e.Status < 500) || e.Status == 502
}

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
		if errBody.Error == "" {
			errBody.Error = fmt.Sprintf("sidecar respondeu %d", resp.StatusCode)
		}
		return &SidecarError{Status: resp.StatusCode, Message: errBody.Error}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
