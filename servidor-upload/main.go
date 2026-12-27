// servidor-upload é a página web onde a clínica de radiologia envia exames
// de pacientes para o OdontoArch.
//
//   - A clínica entra com um login único (usuário + senha) e envia arquivos
//     informando nome e data de nascimento do paciente.
//   - Os arquivos ficam em disco (STORAGE_DIR) e os dados de cada envio
//     (paciente, nome do arquivo, tamanho, SHA-256) ficam no Postgres.
//   - O OdontoArch acessa a API /api/v1 com uma chave própria: lista os
//     pendentes, baixa, confere o SHA-256 e, depois que o usuário confirma,
//     apaga daqui (arquivo e registro).
//
// Configuração por variáveis de ambiente (ver .env.exemplo). Nenhum segredo
// fica no código.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // fuso de São Paulo mesmo em imagem sem tzdata

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

//go:embed templates/*.html
var templatesFS embed.FS

type config struct {
	listen       string
	databaseURL  string
	storageDir   string
	user         string
	passwordHash []byte
	apiKeySHA256 []byte
	maxUpload    int64
	cookieSecure bool
	trustProxy   bool
	clinicName   string
}

func loadConfig() (config, error) {
	c := config{
		listen:       envOr("LISTEN_ADDR", ":8080"),
		databaseURL:  os.Getenv("DATABASE_URL"),
		storageDir:   envOr("STORAGE_DIR", "/dados/arquivos"),
		user:         os.Getenv("CLINICA_USUARIO"),
		passwordHash: []byte(os.Getenv("CLINICA_SENHA_HASH")),
		cookieSecure: os.Getenv("COOKIE_INSEGURO") != "1",
		trustProxy:   os.Getenv("ATRAS_DE_PROXY") == "1",
		clinicName:   envOr("NOME_CONSULTORIO", "OdontoArch"),
	}
	mb, err := strconv.Atoi(envOr("LIMITE_ENVIO_MB", "200"))
	if err != nil || mb <= 0 {
		return c, errors.New("LIMITE_ENVIO_MB inválido")
	}
	c.maxUpload = int64(mb) << 20
	key, err := hex.DecodeString(os.Getenv("ODONTOARCH_CHAVE_SHA256"))
	if err != nil || len(key) != sha256.Size {
		return c, errors.New("ODONTOARCH_CHAVE_SHA256 precisa ser o SHA-256 (hex) da chave do OdontoArch; gere com: servidor-upload gerar-chave")
	}
	c.apiKeySHA256 = key
	if c.databaseURL == "" {
		return c, errors.New("DATABASE_URL não definido")
	}
	if c.user == "" || len(c.passwordHash) == 0 {
		return c, errors.New("CLINICA_USUARIO e CLINICA_SENHA_HASH são obrigatórios; gere o hash com: servidor-upload gerar-senha")
	}
	if _, err := bcrypt.Cost(c.passwordHash); err != nil {
		return c, errors.New("CLINICA_SENHA_HASH não é um hash bcrypt válido")
	}
	return c, nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "gerar-senha":
			cmdHashPassword()
			return
		case "gerar-chave":
			cmdNewKey()
			return
		case "saude":
			// usado pelo healthcheck do contêiner
			resp, err := http.Get("http://127.0.0.1" + envOr("LISTEN_ADDR", ":8080") + "/saude")
			if err != nil || resp.StatusCode != 200 {
				os.Exit(1)
			}
			return
		}
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("configuração: %v", err)
	}
	if err := os.MkdirAll(cfg.storageDir, 0o700); err != nil {
		log.Fatalf("pasta de arquivos: %v", err)
	}
	db, err := sql.Open("pgx", cfg.databaseURL)
	if err != nil {
		log.Fatalf("banco: %v", err)
	}
	defer db.Close()
	if err := waitForDB(db); err != nil {
		log.Fatalf("banco: %v", err)
	}
	if err := migrate(db); err != nil {
		log.Fatalf("criar tabelas: %v", err)
	}

	app := &app{cfg: cfg, db: db, tmpl: parseTemplates(), limiter: newLimiter()}

	srv := &http.Server{
		Addr:              cfg.listen,
		Handler:           app.routes(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go app.cleanupLoop()

	go func() {
		log.Printf("servidor-upload ouvindo em %s", cfg.listen)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func parseTemplates() *template.Template {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("BRT", -3*3600)
	}
	return template.Must(template.New("").Funcs(template.FuncMap{
		"dataBR": func(iso string) string {
			if t, err := time.Parse("2006-01-02", iso); err == nil {
				return t.Format("02/01/2006")
			}
			return iso
		},
		"horaBR":  func(t time.Time) string { return t.In(loc).Format("02/01/2006 15:04") },
		"tamanho": humanSize,
	}).ParseFS(templatesFS, "templates/*.html"))
}

func waitForDB(db *sql.DB) error {
	var err error
	for i := 0; i < 30; i++ {
		if err = db.Ping(); err == nil {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return err
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS envios (
    id                  UUID PRIMARY KEY,
    paciente_nome       TEXT NOT NULL,
    paciente_nascimento DATE NOT NULL,
    nome_arquivo        TEXT NOT NULL,
    tipo                TEXT NOT NULL,
    tamanho             BIGINT NOT NULL,
    sha256              TEXT NOT NULL,
    enviado_em          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS envios_enviado_em ON envios (enviado_em);
CREATE TABLE IF NOT EXISTS sessoes (
    token_sha256 TEXT PRIMARY KEY,
    csrf         TEXT NOT NULL,
    expira_em    TIMESTAMPTZ NOT NULL
);`)
	return err
}

type app struct {
	cfg     config
	db      *sql.DB
	tmpl    *template.Template
	limiter *limiter
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /saude", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /{$}", a.handleHome)
	mux.HandleFunc("GET /entrar", a.handleLoginPage)
	mux.HandleFunc("POST /entrar", a.handleLogin)
	mux.HandleFunc("POST /sair", a.handleLogout)
	mux.HandleFunc("POST /enviar", a.handleUpload)
	mux.HandleFunc("POST /excluir/{id}", a.handleClinicDelete)

	mux.HandleFunc("GET /api/v1/documentos", a.requireAPIKey(a.apiList))
	mux.HandleFunc("GET /api/v1/documentos/{id}/arquivo", a.requireAPIKey(a.apiDownload))
	mux.HandleFunc("DELETE /api/v1/documentos/{id}", a.requireAPIKey(a.apiDelete))
	return securityHeaders(requestLog(mux))
}

// --- utilidades HTTP ---

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }

// requestLog registra método, caminho e status. Sem query string e sem
// corpo: nada de dado de paciente no log.
func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if r.URL.Path != "/saude" {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) clientIP(r *http.Request) string {
	if a.cfg.trustProxy {
		if ip := r.Header.Get("X-Real-IP"); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// --- limite de tentativas de login ---

type limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLimiter() *limiter { return &limiter{failures: map[string][]time.Time{}} }

const (
	maxFailures   = 5
	failureWindow = 15 * time.Minute
)

func (l *limiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-failureWindow)
	var recent []time.Time
	for _, t := range l.failures[ip] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(l.failures, ip)
	} else {
		l.failures[ip] = recent
	}
	return len(recent) >= maxFailures
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	l.failures[ip] = append(l.failures[ip], time.Now())
	l.mu.Unlock()
}

func (l *limiter) reset(ip string) {
	l.mu.Lock()
	delete(l.failures, ip)
	l.mu.Unlock()
}

// --- sessão da clínica ---

const cookieName = "envio_sessao"

type session struct {
	csrf string
}

func (a *app) currentSession(r *http.Request) (session, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return session{}, false
	}
	var s session
	err = a.db.QueryRow(`SELECT csrf FROM sessoes WHERE token_sha256 = $1 AND expira_em > now()`, sha256Hex(c.Value)).Scan(&s.csrf)
	if err != nil {
		return session{}, false
	}
	return s, true
}

func (a *app) checkCSRF(r *http.Request, s session) bool {
	return subtle.ConstantTimeCompare([]byte(r.FormValue("csrf")), []byte(s.csrf)) == 1
}

func (a *app) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.currentSession(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, "login.html", map[string]any{"Consultorio": a.cfg.clinicName})
}

func (a *app) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := a.clientIP(r)
	data := map[string]any{"Consultorio": a.cfg.clinicName}
	if a.limiter.blocked(ip) {
		w.WriteHeader(http.StatusTooManyRequests)
		data["Erro"] = "Muitas tentativas. Espere 15 minutos e tente de novo."
		a.render(w, "login.html", data)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	user := r.FormValue("usuario")
	pass := r.FormValue("senha")
	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(a.cfg.user)) == 1
	passOK := bcrypt.CompareHashAndPassword(a.cfg.passwordHash, []byte(pass)) == nil
	if !userOK || !passOK {
		a.limiter.fail(ip)
		log.Printf("login recusado (ip %s)", ip)
		w.WriteHeader(http.StatusUnauthorized)
		data["Erro"] = "Usuário ou senha incorretos."
		a.render(w, "login.html", data)
		return
	}
	a.limiter.reset(ip)
	token := randomHex(32)
	if _, err := a.db.Exec(`INSERT INTO sessoes (token_sha256, csrf, expira_em) VALUES ($1, $2, now() + interval '12 hours')`,
		sha256Hex(token), randomHex(32)); err != nil {
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: a.cfg.cookieSecure, SameSite: http.SameSiteStrictMode, MaxAge: 12 * 3600,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *app) handleLogout(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if s, ok := a.currentSession(r); ok && a.checkCSRF(r, s) {
		if c, err := r.Cookie(cookieName); err == nil {
			_, _ = a.db.Exec(`DELETE FROM sessoes WHERE token_sha256 = $1`, sha256Hex(c.Value))
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.cfg.cookieSecure})
	http.Redirect(w, r, "/entrar", http.StatusSeeOther)
}

// --- página de envio ---

type envio struct {
	ID         string
	Nome       string
	Nascimento string
	Arquivo    string
	Tamanho    int64
	SHA256     string
	EnviadoEm  time.Time
}

func (a *app) pending() ([]envio, error) {
	rows, err := a.db.Query(`SELECT id::text, paciente_nome, to_char(paciente_nascimento, 'YYYY-MM-DD'), nome_arquivo, tamanho, sha256, enviado_em
		FROM envios ORDER BY enviado_em DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []envio
	for rows.Next() {
		var e envio
		if err := rows.Scan(&e.ID, &e.Nome, &e.Nascimento, &e.Arquivo, &e.Tamanho, &e.SHA256, &e.EnviadoEm); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (a *app) handleHome(w http.ResponseWriter, r *http.Request) {
	s, ok := a.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
		return
	}
	a.renderHome(w, s, http.StatusOK, r.URL.Query().Get("ok"), "")
}

func (a *app) renderHome(w http.ResponseWriter, s session, status int, okMsg, errMsg string) {
	list, err := a.pending()
	if err != nil {
		log.Printf("listar envios: %v", err)
		errMsg = "Não consegui carregar a lista de envios."
	}
	msg := ""
	switch okMsg {
	case "enviado":
		msg = "Arquivo(s) enviado(s) com sucesso."
	case "excluido":
		msg = "Envio excluído."
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	a.render(w, "envio.html", map[string]any{
		"Consultorio": a.cfg.clinicName,
		"CSRF":        s.csrf,
		"Envios":      list,
		"Ok":          msg,
		"Erro":        errMsg,
		"LimiteMB":    a.cfg.maxUpload >> 20,
		"Hoje":        time.Now().Format("2006-01-02"),
	})
}

var allowedTypes = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/gif":       true,
	"application/pdf": true,
}

type savedFile struct {
	id, name, mime, sha string
	size                int64
}

func (a *app) handleUpload(w http.ResponseWriter, r *http.Request) {
	s, ok := a.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.maxUpload+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		a.renderHome(w, s, http.StatusBadRequest, "", "Envio inválido.")
		return
	}

	fields := map[string]string{}
	var files []savedFile
	fail := func(status int, msg string) {
		for _, f := range files {
			_ = os.Remove(filepath.Join(a.cfg.storageDir, f.id))
		}
		a.renderHome(w, s, status, "", msg)
	}

	var total int64
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			fail(http.StatusBadRequest, fmt.Sprintf("Envio interrompido ou maior que %d MB.", a.cfg.maxUpload>>20))
			return
		}
		if part.FileName() == "" {
			v, _ := io.ReadAll(io.LimitReader(part, 4096))
			fields[part.FormName()] = strings.TrimSpace(string(v))
			continue
		}
		if part.FormName() != "arquivos" {
			continue
		}
		// O CSRF vem antes dos arquivos no formulário: confere antes de
		// gravar qualquer coisa em disco.
		if subtle.ConstantTimeCompare([]byte(fields["csrf"]), []byte(s.csrf)) != 1 {
			fail(http.StatusForbidden, "Sessão expirada. Recarregue a página.")
			return
		}
		f, err := a.saveFile(part, a.cfg.maxUpload-total)
		if err != nil {
			fail(http.StatusBadRequest, err.Error())
			return
		}
		f.name = cleanFileName(part.FileName())
		total += f.size
		files = append(files, f)
	}

	if subtle.ConstantTimeCompare([]byte(fields["csrf"]), []byte(s.csrf)) != 1 {
		fail(http.StatusForbidden, "Sessão expirada. Recarregue a página.")
		return
	}
	nome := strings.Join(strings.Fields(fields["nome"]), " ")
	nasc := fields["nascimento"]
	if n := len([]rune(nome)); n < 3 || n > 200 {
		fail(http.StatusBadRequest, "Informe o nome completo do paciente.")
		return
	}
	birth, err := time.Parse("2006-01-02", nasc)
	if err != nil || birth.Year() < 1900 || birth.After(time.Now()) {
		fail(http.StatusBadRequest, "Data de nascimento inválida.")
		return
	}
	if len(files) == 0 {
		fail(http.StatusBadRequest, "Escolha ao menos um arquivo.")
		return
	}

	tx, err := a.db.Begin()
	if err != nil {
		fail(http.StatusInternalServerError, "Erro interno ao salvar.")
		return
	}
	defer tx.Rollback()
	for _, f := range files {
		if _, err := tx.Exec(`INSERT INTO envios (id, paciente_nome, paciente_nascimento, nome_arquivo, tipo, tamanho, sha256)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, f.id, nome, nasc, f.name, f.mime, f.size, f.sha); err != nil {
			log.Printf("gravar envio: %v", err)
			fail(http.StatusInternalServerError, "Erro interno ao salvar.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		fail(http.StatusInternalServerError, "Erro interno ao salvar.")
		return
	}
	log.Printf("envio recebido: %d arquivo(s), %s", len(files), humanSize(total))
	http.Redirect(w, r, "/?ok=enviado", http.StatusSeeOther)
}

// saveFile grava o arquivo em STORAGE_DIR/<uuid>, conferindo o tipo pelos
// primeiros bytes e calculando o SHA-256 no caminho.
func (a *app) saveFile(r io.Reader, limit int64) (savedFile, error) {
	tooBig := fmt.Errorf("O envio passou de %d MB.", a.cfg.maxUpload>>20)
	if limit <= 0 {
		return savedFile{}, tooBig
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return savedFile{}, errors.New("Não consegui ler o arquivo.")
	}
	head = head[:n]
	if n == 0 {
		return savedFile{}, errors.New("Um dos arquivos está vazio.")
	}
	mime := http.DetectContentType(head)
	if !allowedTypes[mime] {
		return savedFile{}, errors.New("Tipo de arquivo não aceito. Envie PDF, JPEG, PNG ou GIF.")
	}
	id := newUUID()
	path := filepath.Join(a.cfg.storageDir, id)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return savedFile{}, errors.New("Erro interno ao salvar.")
	}
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(io.MultiReader(bytes.NewReader(head), r), limit+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		os.Remove(path)
		return savedFile{}, errors.New("Envio interrompido.")
	}
	if written > limit {
		os.Remove(path)
		return savedFile{}, tooBig
	}
	return savedFile{id: id, mime: mime, sha: hex.EncodeToString(h.Sum(nil)), size: written}, nil
}

func cleanFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	if len([]rune(name)) > 150 {
		name = string([]rune(name)[:150])
	}
	if name == "" || name == "." {
		name = "arquivo"
	}
	return name
}

func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// handleClinicDelete deixa a clínica apagar um envio feito por engano
// (antes de o consultório baixar).
func (a *app) handleClinicDelete(w http.ResponseWriter, r *http.Request) {
	s, ok := a.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if !a.checkCSRF(r, s) {
		a.renderHome(w, s, http.StatusForbidden, "", "Sessão expirada. Recarregue a página.")
		return
	}
	id := r.PathValue("id")
	if !validUUID(id) {
		a.renderHome(w, s, http.StatusBadRequest, "", "Envio não encontrado.")
		return
	}
	if err := a.deleteEnvio(id, ""); err != nil && !errors.Is(err, sql.ErrNoRows) {
		a.renderHome(w, s, http.StatusInternalServerError, "", "Não consegui excluir.")
		return
	}
	http.Redirect(w, r, "/?ok=excluido", http.StatusSeeOther)
}

var errHashMismatch = errors.New("hash não confere")

func (a *app) deleteEnvio(id, wantSHA string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sha string
	if err := tx.QueryRow(`SELECT sha256 FROM envios WHERE id = $1 FOR UPDATE`, id).Scan(&sha); err != nil {
		return err
	}
	if wantSHA != "" && !strings.EqualFold(sha, wantSHA) {
		return errHashMismatch
	}
	if _, err := tx.Exec(`DELETE FROM envios WHERE id = $1`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(a.cfg.storageDir, id)); err != nil && !os.IsNotExist(err) {
		log.Printf("apagar arquivo %s: %v", id, err)
	}
	return nil
}

func (a *app) render(w http.ResponseWriter, name string, data any) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	if err := a.tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("template %s: %v", name, err)
	}
}

// --- API do OdontoArch ---

func (a *app) requireAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := "api:" + a.clientIP(r)
		if a.limiter.blocked(key) {
			http.Error(w, "muitas tentativas", http.StatusTooManyRequests)
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(token))
		if !ok || subtle.ConstantTimeCompare(sum[:], a.cfg.apiKeySHA256) != 1 {
			a.limiter.fail(key)
			http.Error(w, "não autorizado", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (a *app) apiList(w http.ResponseWriter, r *http.Request) {
	list, err := a.pending()
	if err != nil {
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	type item struct {
		ID         string `json:"id"`
		Nome       string `json:"paciente_nome"`
		Nascimento string `json:"paciente_nascimento"`
		Arquivo    string `json:"nome_arquivo"`
		Tamanho    int64  `json:"tamanho"`
		SHA256     string `json:"sha256"`
		EnviadoEm  string `json:"enviado_em"`
	}
	out := struct {
		Documentos []item `json:"documentos"`
	}{Documentos: []item{}}
	for _, e := range list {
		out.Documentos = append(out.Documentos, item{e.ID, e.Nome, e.Nascimento, e.Arquivo, e.Tamanho, e.SHA256, e.EnviadoEm.UTC().Format(time.RFC3339)})
	}
	writeJSON(w, out)
}

func (a *app) apiDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		http.NotFound(w, r)
		return
	}
	var mime, sha string
	if err := a.db.QueryRow(`SELECT tipo, sha256 FROM envios WHERE id = $1`, id).Scan(&mime, &sha); err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(a.cfg.storageDir, id))
	if err != nil {
		http.Error(w, "arquivo ausente no disco", http.StatusGone)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-SHA256", sha)
	http.ServeContent(w, r, "", time.Time{}, f)
}

func (a *app) apiDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	want := r.URL.Query().Get("sha256")
	if !validUUID(id) || want == "" {
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	err := a.deleteEnvio(id, want)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		http.NotFound(w, r)
	case errors.Is(err, errHashMismatch):
		http.Error(w, "hash não confere", http.StatusConflict)
	case err != nil:
		http.Error(w, "erro interno", http.StatusInternalServerError)
	default:
		log.Printf("envio %s apagado após confirmação do OdontoArch", id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// cleanupLoop apaga sessões vencidas e arquivos órfãos (sem registro).
func (a *app) cleanupLoop() {
	for {
		_, _ = a.db.Exec(`DELETE FROM sessoes WHERE expira_em < now()`)
		if entries, err := os.ReadDir(a.cfg.storageDir); err == nil {
			for _, e := range entries {
				if e.IsDir() || !validUUID(e.Name()) {
					continue
				}
				info, err := e.Info()
				if err != nil || time.Since(info.ModTime()) < time.Hour {
					continue // pode ser um envio em andamento
				}
				var one int
				if err := a.db.QueryRow(`SELECT 1 FROM envios WHERE id = $1`, e.Name()).Scan(&one); errors.Is(err, sql.ErrNoRows) {
					_ = os.Remove(filepath.Join(a.cfg.storageDir, e.Name()))
				}
			}
		}
		time.Sleep(time.Hour)
	}
}
