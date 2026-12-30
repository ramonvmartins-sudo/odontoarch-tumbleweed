package updater

// Atualização só da biblioteca do WhatsApp (Baileys), pelo botão em
// Configurações > WhatsApp. Nunca roda sozinha.
//
// Fluxo: lê a versão do Baileys do sidecar instalado (--version), procura no
// npm a versão estável mais nova da MESMA major, baixa do GitHub o código da
// versão do app em uso, recompila só o sidecar com essa versão do Baileys,
// troca o executável (o atual fica guardado como .anterior) e confere se o
// WhatsApp volta. Se não voltar, põe o anterior de volta sozinho. O botão
// "Voltar à versão anterior" troca os dois a qualquer momento.
//
// A versão escolhida fica em <DataDir>/whatsapp-lib.json; a atualização do
// app usa esse arquivo para não voltar o Baileys para uma versão mais velha
// (ver pinBaileysForBuild).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const baileysPackage = "@whiskeysockets/baileys"

// npmRegistry é a URL do pacote no registro do npm (os testes trocam).
var npmRegistry = "https://registry.npmjs.org/" + baileysPackage

// WhatsAppHooks liga o atualizador ao serviço de WhatsApp sem importar o
// pacote (o main preenche).
type WhatsAppHooks struct {
	SidecarPath func() string
	Pause       func() error
	Resume      func()
	// State devolve o status de conexão (connected, qr, connecting,
	// disconnected, offline...).
	State func() string
}

// Estados da atualização da biblioteca.
const (
	LibIdle    = "aguardando"
	LibWorking = "atualizando"
	LibOK      = "ok"
	LibError   = "erro"
)

type LibStatus struct {
	State          string `json:"state"`
	Message        string `json:"message,omitempty"`
	CurrentVersion string `json:"currentVersion,omitempty"`
	BackupVersion  string `json:"backupVersion,omitempty"`
	LastRun        string `json:"lastRun,omitempty"`
	Log            string `json:"log,omitempty"`
}

type libState struct {
	Version     string `json:"version"`
	Previous    string `json:"previous,omitempty"`
	InstalledAt string `json:"installedAt"`
}

type libRunner struct {
	mu      sync.Mutex
	running bool
	status  LibStatus
	hooks   *WhatsAppHooks

	verMu    sync.Mutex
	verCache map[string]cachedVersion
}

type cachedVersion struct {
	mod     time.Time
	size    int64
	version string
}

// SetWhatsAppHooks liga o botão de atualizar o Baileys ao serviço de
// WhatsApp.
func (s *Service) SetWhatsAppHooks(h WhatsAppHooks) {
	s.lib.mu.Lock()
	s.lib.hooks = &h
	s.lib.mu.Unlock()
}

func (s *Service) libStatePath() string {
	return filepath.Join(filepath.Dir(s.workDir), "whatsapp-lib.json")
}

func (s *Service) readLibState() (libState, bool) {
	b, err := os.ReadFile(s.libStatePath())
	if err != nil {
		return libState{}, false
	}
	var st libState
	if json.Unmarshal(b, &st) != nil || st.Version == "" {
		return libState{}, false
	}
	return st, true
}

func (s *Service) writeLibState(st libState) {
	b, _ := json.MarshalIndent(st, "", "  ")
	if err := os.WriteFile(s.libStatePath(), b, 0o600); err != nil {
		log.Printf("whatsapp-lib: não consegui gravar %s: %v", s.libStatePath(), err)
	}
}

// LibStatus devolve o estado do botão e as versões do sidecar atual e do
// guardado.
func (s *Service) LibStatus() LibStatus {
	s.lib.mu.Lock()
	st := s.lib.status
	hooks := s.lib.hooks
	s.lib.mu.Unlock()
	if st.State == "" {
		st.State = LibIdle
	}
	if hooks != nil && hooks.SidecarPath != nil {
		if p := hooks.SidecarPath(); p != "" {
			st.CurrentVersion = s.exeVersion(p)
			if _, err := os.Stat(p + ".anterior"); err == nil {
				st.BackupVersion = s.exeVersion(p + ".anterior")
				if st.BackupVersion == "" {
					st.BackupVersion = "desconhecida"
				}
			}
		}
	}
	return st
}

func (s *Service) setLib(fn func(st *LibStatus)) {
	s.lib.mu.Lock()
	defer s.lib.mu.Unlock()
	fn(&s.lib.status)
}

// exeVersion pergunta ao sidecar a versão do Baileys (--version), com cache
// pelo tamanho e data do arquivo.
func (s *Service) exeVersion(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	s.lib.verMu.Lock()
	if s.lib.verCache == nil {
		s.lib.verCache = map[string]cachedVersion{}
	}
	if c, ok := s.lib.verCache[path]; ok && c.mod.Equal(fi.ModTime()) && c.size == fi.Size() {
		s.lib.verMu.Unlock()
		return c.version
	}
	s.lib.verMu.Unlock()
	v := runVersion(path)
	s.lib.verMu.Lock()
	s.lib.verCache[path] = cachedVersion{mod: fi.ModTime(), size: fi.Size(), version: v}
	s.lib.verMu.Unlock()
	return v
}

func runVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(out))
	if _, ok := parseSemver(v); !ok {
		return ""
	}
	return v
}

func (s *Service) libBegin() (*WhatsAppHooks, error) {
	s.mu.Lock()
	appRunning := s.running
	s.mu.Unlock()
	if appRunning {
		return nil, ErrBusy
	}
	s.lib.mu.Lock()
	defer s.lib.mu.Unlock()
	if s.lib.running {
		return nil, ErrBusy
	}
	if s.lib.hooks == nil || s.lib.hooks.SidecarPath == nil || s.lib.hooks.SidecarPath() == "" {
		return nil, errors.New("o WhatsApp não está disponível nesta instalação")
	}
	s.lib.running = true
	s.lib.status = LibStatus{State: LibWorking, LastRun: time.Now().Format(time.RFC3339)}
	return s.lib.hooks, nil
}

func (s *Service) libEnd(err error, okMsg string) {
	s.lib.mu.Lock()
	defer s.lib.mu.Unlock()
	s.lib.running = false
	if err != nil {
		s.lib.status.State = LibError
		s.lib.status.Message = err.Error()
		log.Printf("whatsapp-lib: %v", err)
		return
	}
	s.lib.status.State = LibOK
	s.lib.status.Message = okMsg
	log.Printf("whatsapp-lib: %s", okMsg)
}

func (s *Service) libRunning() bool {
	s.lib.mu.Lock()
	defer s.lib.mu.Unlock()
	return s.lib.running
}

// StartLibUpdate começa a atualização do Baileys em segundo plano.
func (s *Service) StartLibUpdate() error {
	if Version == "dev" {
		return errors.New("versão de desenvolvimento: atualize o Baileys pelo código")
	}
	if reason := unsupportedReason(); reason != "" {
		return errors.New(reason)
	}
	hooks, err := s.libBegin()
	if err != nil {
		return err
	}
	go func() {
		msg, err := s.updateLib(context.Background(), hooks)
		s.libEnd(err, msg)
	}()
	return nil
}

// StartLibRollback troca o sidecar atual pelo guardado (.anterior).
func (s *Service) StartLibRollback() error {
	hooks, err := s.libBegin()
	if err != nil {
		return err
	}
	go func() {
		msg, err := s.rollbackLib(hooks)
		s.libEnd(err, msg)
	}()
	return nil
}

func (s *Service) updateLib(ctx context.Context, hooks *WhatsAppHooks) (string, error) {
	logPath := filepath.Join(s.logDir, fmt.Sprintf("whatsapp-lib-%s.log", time.Now().Format("20060102-150405")))
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	var out io.Writer = io.Discard
	if err == nil {
		defer logFile.Close()
		out = logFile
		s.setLib(func(st *LibStatus) { st.Log = logPath })
	}
	logf := func(format string, a ...any) {
		msg := fmt.Sprintf(format, a...)
		fmt.Fprintln(out, msg)
		log.Printf("whatsapp-lib: %s", msg)
	}
	step := func(msg string) {
		logf("== %s", msg)
		s.setLib(func(st *LibStatus) { st.Message = msg })
	}

	sidecar := hooks.SidecarPath()
	current := runVersion(sidecar)
	cur, ok := parseSemver(current)
	if !ok {
		return "", fmt.Errorf("não consegui ler a versão do Baileys do WhatsApp instalado")
	}
	step(fmt.Sprintf("Procurando versão nova do Baileys %d.x (atual %s)...", cur[0], current))
	latest, err := latestSameMajor(ctx, cur[0])
	if err != nil {
		return "", fmt.Errorf("consultar o npm: %w", err)
	}
	if !isNewer(latest, current) {
		return fmt.Sprintf("O Baileys já está na versão mais nova compatível (%s).", current), nil
	}

	if err := os.MkdirAll(s.workDir, 0o700); err != nil {
		return "", fmt.Errorf("criar pasta de trabalho: %w", err)
	}
	srcDir := filepath.Join(s.workDir, "walib-src")
	_ = os.RemoveAll(srcDir)
	defer os.RemoveAll(srcDir)

	step(fmt.Sprintf("Baixando o código do WhatsApp da versão %s do app...", Version))
	url := fmt.Sprintf("https://api.github.com/repos/%s/tarball/%s", Repo, Version)
	logf("== baixando %s", url)
	if err := downloadAndExtract(ctx, url, srcDir); err != nil {
		return "", fmt.Errorf("baixar código: %w", err)
	}
	dir := filepath.Join(srcDir, "whatsapp-sidecar")
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		return "", fmt.Errorf("o código da versão %s não tem o WhatsApp no formato esperado", Version)
	}

	env, err := buildEnv()
	if err != nil {
		return "", err
	}
	npm, err := findToolIn("npm", envPath(env))
	if err != nil {
		return "", err
	}
	run := func(args ...string) error {
		logf("== npm %s", strings.Join(args, " "))
		cctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(cctx, npm, args...)
		cmd.Dir = dir
		cmd.Env = env
		cmd.Stdout = out
		cmd.Stderr = out
		hideWindow(cmd)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("npm %s falhou: %w", args[0], err)
		}
		return nil
	}
	step(fmt.Sprintf("Compilando o WhatsApp com o Baileys %s. Isso pode levar alguns minutos...", latest))
	if err := run("install", "--no-audit", "--no-fund"); err != nil {
		return "", err
	}
	if err := run("install", "--no-audit", "--no-fund", "--save-exact", baileysPackage+"@"+latest); err != nil {
		return "", err
	}
	if err := run("run", "build"); err != nil {
		return "", err
	}
	newBin := filepath.Join(dir, "dist", exeName("odontoarch-whatsapp-sidecar"))
	if got := runVersion(newBin); got != latest {
		return "", fmt.Errorf("o WhatsApp compilado não respondeu a versão certa (veio %q, esperava %s)", got, latest)
	}

	step(fmt.Sprintf("Trocando o WhatsApp pela versão com Baileys %s...", latest))
	wasConnected := hooks.State() == "connected"
	if err := swapIn(hooks, sidecar, newBin, logf); err != nil {
		return "", err
	}

	step("Conferindo se o WhatsApp volta a funcionar...")
	if err := waitHealthy(hooks, wasConnected, 90*time.Second); err != nil {
		logf("== a versão nova não funcionou (%v); voltando para a anterior", err)
		if rbErr := swapBack(hooks, sidecar, logf); rbErr != nil {
			return "", fmt.Errorf("o WhatsApp com Baileys %s não funcionou (%v) e não consegui voltar para o anterior: %v", latest, err, rbErr)
		}
		return "", fmt.Errorf("o WhatsApp com Baileys %s não funcionou (%v); voltei para a versão anterior (%s)", latest, err, current)
	}

	s.writeLibState(libState{Version: latest, Previous: current, InstalledAt: time.Now().Format(time.RFC3339)})
	return fmt.Sprintf("Baileys atualizado de %s para %s.", current, latest), nil
}

func (s *Service) rollbackLib(hooks *WhatsAppHooks) (string, error) {
	sidecar := hooks.SidecarPath()
	backup := sidecar + ".anterior"
	if _, err := os.Stat(backup); err != nil {
		return "", errors.New("não há versão anterior guardada")
	}
	current := runVersion(sidecar)
	previous := runVersion(backup)
	logf := func(format string, a ...any) { log.Printf("whatsapp-lib: "+format, a...) }
	s.setLib(func(st *LibStatus) { st.Message = "Voltando para a versão anterior..." })
	if err := hooks.Pause(); err != nil {
		return "", err
	}
	defer hooks.Resume()
	tmp := sidecar + ".troca"
	_ = removeFile(tmp)
	if err := retryFileOp(func() error { return renameFile(sidecar, tmp) }); err != nil {
		return "", fmt.Errorf("trocar o WhatsApp: %w", err)
	}
	if err := retryFileOp(func() error { return renameFile(backup, sidecar) }); err != nil {
		_ = renameFile(tmp, sidecar)
		return "", fmt.Errorf("trocar o WhatsApp: %w", err)
	}
	if err := retryFileOp(func() error { return renameFile(tmp, backup) }); err != nil {
		logf("não consegui guardar a versão trocada como .anterior: %v", err)
	}
	if previous != "" {
		s.writeLibState(libState{Version: previous, Previous: current, InstalledAt: time.Now().Format(time.RFC3339)})
	}
	return fmt.Sprintf("Voltei o Baileys de %s para %s.", orUnknown(current), orUnknown(previous)), nil
}

func orUnknown(v string) string {
	if v == "" {
		return "versão desconhecida"
	}
	return v
}

// swapIn para o sidecar, guarda o atual como .anterior, põe o novo no lugar
// e sobe de novo.
func swapIn(hooks *WhatsAppHooks, dst, newBin string, logf func(string, ...any)) error {
	if err := hooks.Pause(); err != nil {
		return err
	}
	defer hooks.Resume()
	backup := dst + ".anterior"
	tmp := dst + ".new"
	_ = removeFile(tmp)
	if err := copyFile(newBin, tmp); err != nil {
		return fmt.Errorf("copiar o WhatsApp novo: %w", err)
	}
	if err := retryFileOp(func() error { return removeIfExists(backup) }); err != nil {
		_ = removeFile(tmp)
		return fmt.Errorf("apagar a versão anterior guardada: %w", err)
	}
	if err := retryFileOp(func() error { return renameFile(dst, backup) }); err != nil {
		_ = removeFile(tmp)
		return fmt.Errorf("guardar o WhatsApp atual: %w", err)
	}
	if err := retryFileOp(func() error { return renameFile(tmp, dst) }); err != nil {
		_ = renameFile(backup, dst)
		_ = removeFile(tmp)
		return fmt.Errorf("instalar o WhatsApp novo: %w", err)
	}
	logf("== WhatsApp trocado (o anterior ficou em %s)", filepath.Base(backup))
	return nil
}

// swapBack desfaz swapIn: o que não funcionou fica como .falhou.
func swapBack(hooks *WhatsAppHooks, dst string, logf func(string, ...any)) error {
	if err := hooks.Pause(); err != nil {
		return err
	}
	defer hooks.Resume()
	backup := dst + ".anterior"
	failed := dst + ".falhou"
	_ = removeIfExists(failed)
	if err := retryFileOp(func() error { return renameFile(dst, failed) }); err != nil {
		return err
	}
	if err := retryFileOp(func() error { return renameFile(backup, dst) }); err != nil {
		_ = renameFile(failed, dst)
		return err
	}
	logf("== voltei para o WhatsApp anterior (o que falhou ficou em %s)", filepath.Base(failed))
	return nil
}

func removeIfExists(p string) error {
	if _, err := os.Stat(p); err != nil {
		return nil
	}
	return removeFile(p)
}

// waitHealthy espera o sidecar novo funcionar: se estava conectado, precisa
// conectar de novo; se não estava, basta responder e mostrar QR ou
// conectar.
func waitHealthy(hooks *WhatsAppHooks, wasConnected bool, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	last := ""
	for time.Now().Before(deadline) {
		last = hooks.State()
		if last == "connected" || (!wasConnected && last == "qr") {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	if wasConnected {
		return fmt.Errorf("não reconectou em %s (estado: %s)", timeout, last)
	}
	return fmt.Errorf("não respondeu em %s (estado: %s)", timeout, last)
}

func envPath(env []string) string {
	for _, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			return kv[5:]
		}
	}
	return os.Getenv("PATH")
}

// latestSameMajor devolve a versão estável mais nova do Baileys com a major
// dada (sem pré-lançamentos nem versões marcadas como obsoletas).
func latestSameMajor(ctx context.Context, major int) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, npmRegistry, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "OdontoArch-updater")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("npm respondeu %d", resp.StatusCode)
	}
	var doc struct {
		Versions map[string]struct {
			Deprecated json.RawMessage `json:"deprecated"`
		} `json:"versions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "", err
	}
	best := ""
	var bestV [3]int
	for v, meta := range doc.Versions {
		if strings.Contains(v, "-") || len(meta.Deprecated) > 0 && string(meta.Deprecated) != "false" {
			continue
		}
		p, ok := parseSemver(v)
		if !ok || p[0] != major {
			continue
		}
		if best == "" || semverLess(bestV, p) {
			best, bestV = v, p
		}
	}
	if best == "" {
		return "", fmt.Errorf("nenhuma versão %d.x estável no npm", major)
	}
	return best, nil
}

func semverLess(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// pinBaileysForBuild, na atualização do app, mantém o Baileys que o botão
// instalou quando ele é mais novo (mesma major) que o da versão nova do
// app: troca a dependência no package.json do código baixado antes do
// wails build (que roda npm install no sidecar).
func (s *Service) pinBaileysForBuild(srcDir string, logf func(string, ...any)) {
	st, ok := s.readLibState()
	if !ok {
		return
	}
	dir := filepath.Join(srcDir, "whatsapp-sidecar")
	releaseVer := lockedBaileysVersion(filepath.Join(dir, "package-lock.json"))
	want, ok1 := parseSemver(st.Version)
	have, ok2 := parseSemver(releaseVer)
	if !ok1 || !ok2 || want[0] != have[0] || !semverLess(have, want) {
		return
	}
	pkgPath := filepath.Join(dir, "package.json")
	b, err := os.ReadFile(pkgPath)
	if err != nil {
		return
	}
	var pkg map[string]any
	if json.Unmarshal(b, &pkg) != nil {
		return
	}
	deps, _ := pkg["dependencies"].(map[string]any)
	if deps == nil {
		return
	}
	deps[baileysPackage] = st.Version
	out, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(pkgPath, out, 0o644); err != nil {
		logf("== não consegui manter o Baileys %s: %v", st.Version, err)
		return
	}
	logf("== mantendo o Baileys %s instalado pelo botão (a versão nova do app traz %s)", st.Version, releaseVer)
}

func lockedBaileysVersion(lockPath string) string {
	b, err := os.ReadFile(lockPath)
	if err != nil {
		return ""
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if json.Unmarshal(b, &lock) != nil {
		return ""
	}
	return lock.Packages["node_modules/"+baileysPackage].Version
}
