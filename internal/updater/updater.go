// Package updater mantém o OdontoArch atualizado a partir do GitHub.
//
// Fluxo: alguns segundos depois de abrir, o app consulta a última Release
// publicada no repositório (GitHub Releases). Se a tag dela for mais nova
// que a versão em execução, baixa o código-fonte daquela tag, COMPILA nesta
// máquina (wails build, que também compila o frontend e o sidecar do
// WhatsApp), testa o binário novo e troca os executáveis da pasta de
// instalação. A versão nova passa a valer quando o app for reaberto — o app
// não se reinicia sozinho no meio do atendimento.
//
// As ferramentas de build (Go, Node/npm, Wails CLI e, no Linux, gcc,
// pkg-config e webkit2gtk) são instaladas pelo instalador
// (instalador/windows e instalador/linux).
//
// Publicar uma versão = criar uma Release no GitHub com tag vX.Y.Z. Commits
// sem Release não chegam às clínicas.
package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Version é gravada no build com
//
//	-ldflags "-X odontoarch/internal/updater.Version=v1.2.3"
//
// Um build sem isso (wails dev, build manual) fica como "dev" e não se
// atualiza sozinho.
var Version = "dev"

// Repo é o repositório público de onde as atualizações vêm. Pode ser trocado
// no build com -X odontoarch/internal/updater.Repo=dono/repo.
var Repo = "ramonvmartins-sudo/odontoarch-tumbleweed"

const settingAutoUpdate = "auto_update_enabled"

// Estados possíveis em Status.State.
const (
	StateDev         = "dev"
	StateDisabled    = "desativada"
	StateIdle        = "aguardando"
	StateChecking    = "verificando"
	StateUpToDate    = "atualizada"
	StateBuilding    = "compilando"
	StateReady       = "pronta_reiniciar"
	StateError       = "erro"
	StateUnsupported = "indisponivel"
)

type Status struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	State          string `json:"state"`
	Message        string `json:"message,omitempty"`
	LastCheck      string `json:"lastCheck,omitempty"`
	BuildLog       string `json:"buildLog,omitempty"`
	AutoEnabled    bool   `json:"autoEnabled"`
	LogDir         string `json:"logDir,omitempty"`
}

type Service struct {
	db      *sql.DB
	workDir string // <DataDir>/update
	logDir  string // pasta fixa de logs (applog.Dir)

	mu      sync.Mutex
	status  Status
	running bool
}

func NewService(db *sql.DB, dataDir, logDir string) *Service {
	s := &Service{db: db, workDir: filepath.Join(dataDir, "update"), logDir: logDir}
	s.status = Status{CurrentVersion: Version, State: StateIdle, LogDir: logDir}
	return s
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status
	st.AutoEnabled = s.autoEnabled()
	return st
}

func (s *Service) setStatus(fn func(st *Status)) {
	s.mu.Lock()
	fn(&s.status)
	s.mu.Unlock()
}

func (s *Service) autoEnabled() bool {
	var v string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, settingAutoUpdate).Scan(&v)
	if err != nil {
		return true // padrão: ligado
	}
	return v != "0"
}

func (s *Service) SetAutoEnabled(enabled bool) error {
	v := "0"
	if enabled {
		v = "1"
	}
	_, err := s.db.Exec(`INSERT INTO app_settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingAutoUpdate, v)
	return err
}

// Start limpa sobras da troca anterior e agenda a verificação automática.
func (s *Service) Start(ctx context.Context) {
	cleanupOldBinaries()
	if Version == "dev" {
		s.setStatus(func(st *Status) {
			st.State = StateDev
			st.Message = "Versão de desenvolvimento: a atualização automática fica desligada."
		})
		return
	}
	if reason := unsupportedReason(); reason != "" {
		s.setStatus(func(st *Status) { st.State = StateUnsupported; st.Message = reason })
		log.Printf("atualização: indisponível nesta instalação: %s", reason)
		return
	}
	if !s.autoEnabled() {
		s.setStatus(func(st *Status) { st.State = StateDisabled })
		return
	}
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
		}
		if err := s.CheckAndUpdate(ctx); err != nil {
			log.Printf("atualização: %v", err)
		}
	}()
}

var ErrBusy = errors.New("já existe uma verificação ou compilação em andamento")

// CheckAndUpdate consulta o GitHub e, se houver versão nova, compila e
// instala. Bloqueia até terminar (chame em goroutine).
func (s *Service) CheckAndUpdate(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return ErrBusy
	}
	if s.status.State == StateReady {
		s.mu.Unlock()
		return nil // já instalada, falta só reabrir
	}
	s.running = true
	s.status.State = StateChecking
	s.status.Message = ""
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	fail := func(err error) error {
		s.setStatus(func(st *Status) { st.State = StateError; st.Message = err.Error() })
		return err
	}

	if Version == "dev" {
		return fail(errors.New("versão de desenvolvimento não se atualiza sozinha"))
	}
	if reason := unsupportedReason(); reason != "" {
		return fail(errors.New(reason))
	}

	rel, err := latestRelease(ctx)
	now := time.Now().Format(time.RFC3339)
	s.setStatus(func(st *Status) { st.LastCheck = now })
	if err != nil {
		return fail(fmt.Errorf("consultar GitHub: %w", err))
	}
	s.setStatus(func(st *Status) { st.LatestVersion = rel.TagName })
	if !isNewer(rel.TagName, Version) {
		s.setStatus(func(st *Status) { st.State = StateUpToDate; st.Message = "" })
		log.Printf("atualização: versão %s é a mais recente", Version)
		return nil
	}

	log.Printf("atualização: versão nova %s disponível (atual %s), compilando", rel.TagName, Version)
	s.setStatus(func(st *Status) {
		st.State = StateBuilding
		st.Message = "Baixando e compilando a versão " + rel.TagName + ". Isso pode levar alguns minutos."
	})

	buildLogPath := filepath.Join(s.logDir, fmt.Sprintf("atualizacao-%s-%s.log", rel.TagName, time.Now().Format("20060102-150405")))
	s.setStatus(func(st *Status) { st.BuildLog = buildLogPath })
	if err := s.buildAndInstall(ctx, rel, buildLogPath); err != nil {
		log.Printf("atualização: falhou (detalhes em %s): %v", buildLogPath, err)
		return fail(fmt.Errorf("%w (detalhes em %s)", err, buildLogPath))
	}

	log.Printf("atualização: versão %s instalada; vale ao reabrir o app", rel.TagName)
	s.setStatus(func(st *Status) {
		st.State = StateReady
		st.Message = "Versão " + rel.TagName + " instalada. Feche e abra o OdontoArch para usar."
	})
	return nil
}

func (s *Service) buildAndInstall(ctx context.Context, rel release, buildLogPath string) error {
	if err := os.MkdirAll(s.workDir, 0o700); err != nil {
		return fmt.Errorf("criar pasta de trabalho: %w", err)
	}
	logFile, err := os.OpenFile(buildLogPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("criar log da compilação: %w", err)
	}
	defer logFile.Close()
	logf := func(format string, a ...any) { fmt.Fprintf(logFile, format+"\n", a...) }

	installDir, err := installDir()
	if err != nil {
		return err
	}
	if err := checkWritable(installDir); err != nil {
		return fmt.Errorf("sem permissão de escrita em %s: %w", installDir, err)
	}

	srcDir := filepath.Join(s.workDir, "src-"+sanitize(rel.TagName))
	_ = os.RemoveAll(srcDir)
	defer os.RemoveAll(srcDir)

	logf("== baixando %s (%s)", rel.TagName, rel.TarballURL)
	if err := downloadAndExtract(ctx, rel.TarballURL, srcDir); err != nil {
		return fmt.Errorf("baixar código: %w", err)
	}

	env, err := buildEnv()
	if err != nil {
		logf("== ferramentas: %v", err)
		return err
	}
	wails, err := findTool("wails")
	if err != nil {
		return err
	}

	// -skipbindings: gerar bindings executa o app, que tenta abrir a porta
	// 8420 — ocupada pelo próprio app aberto, que é quem roda este build.
	// O frontend não usa os bindings Go (só wailsjs/runtime, versionado).
	args := []string{"build", "-clean", "-trimpath", "-skipbindings",
		"-ldflags", fmt.Sprintf("-X odontoarch/internal/updater.Version=%s", rel.TagName)}
	if runtime.GOOS == "linux" && hasWebkit41(env) {
		args = append(args, "-tags", "webkit2_41")
	}
	logf("== %s %s", wails, strings.Join(args, " "))
	buildCtx, cancel := context.WithTimeout(ctx, 60*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(buildCtx, wails, args...)
	cmd.Dir = srcDir
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	hideWindow(cmd)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("compilação falhou: %w", err)
	}

	newMain := filepath.Join(srcDir, "build", "bin", exeName("odontoarch"))
	newSidecar := filepath.Join(srcDir, "whatsapp-sidecar", "dist", exeName("odontoarch-whatsapp-sidecar"))
	for _, f := range []string{newMain, newSidecar} {
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("compilação não gerou %s", filepath.Base(f))
		}
	}

	// Testa o binário novo antes de trocar: ele precisa abrir e responder a
	// versão certa.
	testCtx, cancelTest := context.WithTimeout(ctx, 30*time.Second)
	defer cancelTest()
	test := exec.CommandContext(testCtx, newMain, "--versao")
	test.Env = env
	hideWindow(test)
	out, err := test.CombinedOutput()
	logf("== teste do binário novo: %s", strings.TrimSpace(string(out)))
	if err != nil || !strings.Contains(string(out), rel.TagName) {
		return fmt.Errorf("binário novo não passou no teste (%v)", err)
	}

	logf("== instalando em %s", installDir)
	if err := replaceFiles(installDir, map[string]string{
		exeName("odontoarch"):                  newMain,
		exeName("odontoarch-whatsapp-sidecar"): newSidecar,
	}); err != nil {
		return fmt.Errorf("instalar: %w", err)
	}
	logf("== ok")
	return nil
}

// --- GitHub ---

type release struct {
	TagName    string `json:"tag_name"`
	TarballURL string `json:"tarball_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

var httpClient = &http.Client{Timeout: 10 * time.Minute}

func latestRelease(ctx context.Context) (release, error) {
	url := "https://api.github.com/repos/" + Repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "OdontoArch-updater")
	resp, err := httpClient.Do(req)
	if err != nil {
		return release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return release{}, errors.New("nenhuma versão publicada ainda")
	}
	if resp.StatusCode != http.StatusOK {
		return release{}, fmt.Errorf("GitHub respondeu %d", resp.StatusCode)
	}
	var r release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return release{}, err
	}
	if r.TagName == "" || r.TarballURL == "" {
		return release{}, errors.New("resposta do GitHub sem tag")
	}
	return r, nil
}

func downloadAndExtract(ctx context.Context, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OdontoArch-updater")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download respondeu %d", resp.StatusCode)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	destAbs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		// O tarball do GitHub vem dentro de uma pasta "dono-repo-sha/":
		// descarta esse primeiro nível.
		parts := strings.SplitN(filepath.ToSlash(h.Name), "/", 2)
		if len(parts) < 2 || parts[1] == "" {
			continue
		}
		target := filepath.Join(destAbs, filepath.FromSlash(parts[1]))
		if !strings.HasPrefix(target, destAbs+string(os.PathSeparator)) {
			return fmt.Errorf("caminho inválido no pacote: %s", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.FileInfo().Mode()&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, io.LimitReader(tr, 500<<20)); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		default:
			// links simbólicos e afins não são usados no repositório
		}
	}
	return nil
}

// isNewer compara tags no formato vX.Y.Z (o "v" é opcional). Se alguma não
// estiver nesse formato, qualquer tag diferente da atual conta como nova.
func isNewer(latest, current string) bool {
	if latest == current {
		return false
	}
	a, okA := parseSemver(latest)
	b, okB := parseSemver(current)
	if !okA || !okB {
		return true
	}
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func parseSemver(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// --- ferramentas de build ---

// toolDirs são as pastas onde o instalador põe (ou onde normalmente ficam)
// Go, Node e Wails. Entram no começo do PATH da compilação porque o app,
// aberto pelo atalho, pode ter herdado um PATH antigo (de antes da
// instalação das ferramentas).
func toolDirs() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		pf := os.Getenv("ProgramFiles")
		if pf == "" {
			pf = `C:\Program Files`
		}
		return []string{
			`C:\OdontoArch\ferramentas\bin`,
			filepath.Join(pf, "Go", "bin"),
			filepath.Join(pf, "nodejs"),
			filepath.Join(home, "go", "bin"),
		}
	default:
		return []string{
			filepath.Join(home, ".local", "share", "odontoarch", "ferramentas", "bin"),
			"/usr/local/go/bin",
			"/usr/lib/go/bin",
			filepath.Join(home, "go", "bin"),
			"/usr/local/bin",
			"/usr/bin",
		}
	}
}

func buildEnv() ([]string, error) {
	path := strings.Join(toolDirs(), string(os.PathListSeparator)) + string(os.PathListSeparator) + os.Getenv("PATH")
	env := []string{}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+path)
	var missing []string
	for _, t := range []string{"go", "node", "npm", "wails"} {
		if _, err := findToolIn(t, path); err != nil {
			missing = append(missing, t)
		}
	}
	if runtime.GOOS == "linux" {
		for _, t := range []string{"gcc", "pkg-config"} {
			if _, err := findToolIn(t, path); err != nil {
				missing = append(missing, t)
			}
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("faltam ferramentas de compilação: %s (rode o instalador de novo)", strings.Join(missing, ", "))
	}
	return env, nil
}

func findTool(name string) (string, error) {
	return findToolIn(name, strings.Join(toolDirs(), string(os.PathListSeparator))+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func findToolIn(name, path string) (string, error) {
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".cmd", ".bat"}
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		for _, ext := range exts {
			p := filepath.Join(dir, name+ext)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("%s não encontrado", name)
}

func hasWebkit41(env []string) bool {
	pc, err := findTool("pkg-config")
	if err != nil {
		return false
	}
	cmd := exec.Command(pc, "--exists", "webkit2gtk-4.1")
	cmd.Env = env
	return cmd.Run() == nil
}

// --- instalação ---

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func installDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}

func unsupportedReason() string {
	if os.Getenv("APPIMAGE") != "" {
		return "Este OdontoArch roda como AppImage, que não pode ser atualizado no lugar. Instale com o instalador do Linux para ter atualização automática."
	}
	return ""
}

func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".teste-escrita-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// replaceFiles troca cada arquivo de destino pelo novo. O arquivo atual é
// renomeado para .old (no Windows não dá para sobrescrever um .exe em
// execução, mas dá para renomeá-lo) e apagado no próximo início do app. Se
// algo falhar no meio, o que já foi trocado volta ao original.
func replaceFiles(dir string, files map[string]string) error {
	type done struct{ dst, old string }
	var swapped []done
	rollback := func() {
		for _, d := range swapped {
			_ = os.Remove(d.dst)
			_ = os.Rename(d.old, d.dst)
		}
	}
	for name, src := range files {
		dst := filepath.Join(dir, name)
		tmp := dst + ".new"
		if err := copyFile(src, tmp); err != nil {
			rollback()
			return err
		}
		old := dst + ".old"
		_ = os.Remove(old)
		hadOld := false
		if _, err := os.Stat(dst); err == nil {
			if err := os.Rename(dst, old); err != nil {
				_ = os.Remove(tmp)
				rollback()
				return err
			}
			hadOld = true
		}
		if err := os.Rename(tmp, dst); err != nil {
			if hadOld {
				_ = os.Rename(old, dst)
			}
			_ = os.Remove(tmp)
			rollback()
			return err
		}
		if hadOld {
			swapped = append(swapped, done{dst: dst, old: old})
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func cleanupOldBinaries() {
	dir, err := installDir()
	if err != nil {
		return
	}
	for _, name := range []string{exeName("odontoarch"), exeName("odontoarch-whatsapp-sidecar")} {
		_ = os.Remove(filepath.Join(dir, name+".old"))
	}
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
}
