// Package remotedocs traz para o prontuário os documentos que a clínica de
// radiologia enviou pela página de upload remoto (servidor-upload/).
//
// No início do app (e quando o usuário pede em Configurações), o OdontoArch
// lista os documentos pendentes no servidor. Cada um vem com nome e data de
// nascimento do paciente: se houver exatamente um paciente cadastrado com
// esse nome (sem diferenciar acento/maiúscula) e essa data, o arquivo é
// baixado, conferido pelo SHA-256 e anexado aos documentos do paciente. A
// cópia do servidor só é apagada depois que o usuário confirma, num diálogo,
// e depois de uma nova conferência do arquivo já gravado no disco.
package remotedocs

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"odontoarch/internal/documents"
)

const (
	keyURL   = "remote_docs_url"
	keyToken = "remote_docs_token"

	maxDownload = 200 << 20 // 200 MB, mesmo limite da página
)

// Status de uma importação (coluna remote_document_imports.status).
const (
	StatusAwaiting  = "aguardando_confirmacao"
	StatusDeleted   = "apagado_no_servidor"
	StatusNoPatient = "sem_paciente"
)

type Settings struct {
	URL      string `json:"url"`
	HasToken bool   `json:"hasToken"`
}

type SettingsInput struct {
	URL   string `json:"url"`
	Token string `json:"token"` // vazio = manter a chave já gravada
}

// Pending é um documento baixado que espera a confirmação do usuário para
// ser apagado do servidor.
type Pending struct {
	RemoteID     string `json:"remoteId"`
	DocumentID   string `json:"documentId"`
	PatientID    string `json:"patientId"`
	PatientName  string `json:"patientName"`
	OriginalName string `json:"originalName"`
	SHA256       string `json:"sha256"`
	ImportedAt   string `json:"importedAt"`
}

// Unmatched é um documento que ficou no servidor porque não achamos um
// único paciente com aquele nome e data de nascimento.
type Unmatched struct {
	RemoteID     string `json:"remoteId"`
	PatientName  string `json:"patientName"`
	BirthDate    string `json:"birthDate"`
	OriginalName string `json:"originalName"`
	Reason       string `json:"reason"`
}

type State struct {
	Configured bool        `json:"configured"`
	Syncing    bool        `json:"syncing"`
	LastSync   string      `json:"lastSync,omitempty"`
	LastError  string      `json:"lastError,omitempty"`
	Pending    []Pending   `json:"pending"`
	Unmatched  []Unmatched `json:"unmatched"`
}

type Service struct {
	db   *sql.DB
	docs *documents.Service

	mu        sync.Mutex
	syncing   bool
	lastSync  string
	lastError string
	unmatched []Unmatched
}

func NewService(db *sql.DB, docs *documents.Service) *Service {
	return &Service{db: db, docs: docs}
}

// --- configuração ---

func (s *Service) getSetting(key string) string {
	var v string
	_ = s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, key).Scan(&v)
	return v
}

func (s *Service) setSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO app_settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Service) GetSettings() Settings {
	return Settings{URL: s.getSetting(keyURL), HasToken: s.getSetting(keyToken) != ""}
}

func (s *Service) UpdateSettings(in SettingsInput) (Settings, error) {
	u := strings.TrimRight(strings.TrimSpace(in.URL), "/")
	if u != "" {
		parsed, err := url.Parse(u)
		if err != nil || parsed.Host == "" {
			return Settings{}, errors.New("endereço inválido")
		}
		if parsed.Scheme != "https" {
			return Settings{}, errors.New("o endereço precisa começar com https://")
		}
	}
	if err := s.setSetting(keyURL, u); err != nil {
		return Settings{}, err
	}
	if t := strings.TrimSpace(in.Token); t != "" {
		if err := s.setSetting(keyToken, t); err != nil {
			return Settings{}, err
		}
	}
	return s.GetSettings(), nil
}

// --- cliente HTTP do servidor de upload ---

type remoteDoc struct {
	ID          string `json:"id"`
	PatientName string `json:"paciente_nome"`
	BirthDate   string `json:"paciente_nascimento"`
	FileName    string `json:"nome_arquivo"`
	Size        int64  `json:"tamanho"`
	SHA256      string `json:"sha256"`
	UploadedAt  string `json:"enviado_em"`
}

var client = &http.Client{Timeout: 10 * time.Minute}

func (s *Service) request(ctx context.Context, method, path string) (*http.Response, error) {
	base, token := s.getSetting(keyURL), s.getSetting(keyToken)
	if base == "" || token == "" {
		return nil, errors.New("upload remoto não configurado")
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "OdontoArch")
	return client.Do(req)
}

func (s *Service) listRemote(ctx context.Context) ([]remoteDoc, error) {
	resp, err := s.request(ctx, http.MethodGet, "/api/v1/documentos")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("o servidor recusou a chave de acesso")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("servidor respondeu %d", resp.StatusCode)
	}
	var body struct {
		Documentos []remoteDoc `json:"documentos"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 10<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("resposta inválida do servidor: %w", err)
	}
	return body.Documentos, nil
}

// --- sincronização ---

// Sync baixa os pendentes do servidor. Erros de rede ficam em LastError e
// não impedem nada do resto do app.
func (s *Service) Sync(ctx context.Context) error {
	s.mu.Lock()
	if s.syncing {
		s.mu.Unlock()
		return nil
	}
	s.syncing = true
	s.mu.Unlock()

	err := s.sync(ctx)

	s.mu.Lock()
	s.syncing = false
	s.lastSync = time.Now().Format(time.RFC3339)
	if err != nil {
		s.lastError = err.Error()
	} else {
		s.lastError = ""
	}
	s.mu.Unlock()
	return err
}

func (s *Service) sync(ctx context.Context) error {
	if s.getSetting(keyURL) == "" || s.getSetting(keyToken) == "" {
		return nil
	}
	docs, err := s.listRemote(ctx)
	if err != nil {
		return err
	}
	var unmatched []Unmatched
	imported := 0
	for _, d := range docs {
		var status string
		err := s.db.QueryRow(`SELECT status FROM remote_document_imports WHERE remote_id = ?`, d.ID).Scan(&status)
		if err == nil && status == StatusAwaiting {
			continue // já baixado, esperando confirmação
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		patientID, reason, err := s.matchPatient(d.PatientName, d.BirthDate)
		if err != nil {
			return err
		}
		if patientID == "" {
			unmatched = append(unmatched, Unmatched{
				RemoteID: d.ID, PatientName: d.PatientName, BirthDate: d.BirthDate,
				OriginalName: d.FileName, Reason: reason,
			})
			continue
		}
		if err := s.importOne(ctx, d, patientID); err != nil {
			log.Printf("upload remoto: documento %s não importado: %v", d.ID, err)
			unmatched = append(unmatched, Unmatched{
				RemoteID: d.ID, PatientName: d.PatientName, BirthDate: d.BirthDate,
				OriginalName: d.FileName, Reason: "erro ao baixar: " + err.Error(),
			})
			continue
		}
		imported++
	}
	s.mu.Lock()
	s.unmatched = unmatched
	s.mu.Unlock()
	log.Printf("upload remoto: %d no servidor, %d importado(s) agora, %d sem paciente correspondente", len(docs), imported, len(unmatched))
	return nil
}

// normalizeName tira acentos, caixa e espaços repetidos.
func normalizeName(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.Join(strings.Fields(strings.ToLower(out)), " ")
}

func (s *Service) matchPatient(name, birthDate string) (string, string, error) {
	if _, err := time.Parse("2006-01-02", birthDate); err != nil {
		return "", "data de nascimento inválida", nil
	}
	rows, err := s.db.Query(`SELECT id, name FROM patients WHERE birth_date = ?`, birthDate)
	if err != nil {
		return "", "", fmt.Errorf("buscar paciente: %w", err)
	}
	defer rows.Close()
	want := normalizeName(name)
	var found []string
	for rows.Next() {
		var id, n string
		if err := rows.Scan(&id, &n); err != nil {
			return "", "", err
		}
		if normalizeName(n) == want {
			found = append(found, id)
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	switch len(found) {
	case 1:
		return found[0], "", nil
	case 0:
		return "", "nenhum paciente com esse nome e data de nascimento", nil
	default:
		return "", "mais de um paciente com esse nome e data de nascimento", nil
	}
}

func (s *Service) importOne(ctx context.Context, d remoteDoc, patientID string) error {
	resp, err := s.request(ctx, http.MethodGet, "/api/v1/documentos/"+url.PathEscape(d.ID)+"/arquivo")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("servidor respondeu %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp("", "odontoarch-remoto-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return fmt.Errorf("download interrompido: %w", err)
	}
	if n > maxDownload {
		return errors.New("arquivo maior que o limite")
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, d.SHA256) {
		return errors.New("o arquivo chegou diferente do que está no servidor (hash não confere)")
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}

	doc, err := s.docs.Upload(patientID, d.FileName, "", "", tmp)
	if err != nil {
		return err
	}
	// Confere o que de fato ficou gravado na pasta de documentos.
	stored, err := fileSHA256(s.docs.FullPath(doc))
	if err != nil || !strings.EqualFold(stored, d.SHA256) {
		_ = s.docs.Delete(doc.ID)
		return errors.New("a cópia gravada no disco não confere com o servidor")
	}

	_, err = s.db.Exec(`INSERT INTO remote_document_imports
		(remote_id, document_id, patient_id, original_name, sha256, status, imported_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(remote_id) DO UPDATE SET document_id = excluded.document_id,
			patient_id = excluded.patient_id, original_name = excluded.original_name,
			sha256 = excluded.sha256, status = excluded.status, imported_at = excluded.imported_at,
			resolved_at = NULL`,
		d.ID, doc.ID, patientID, d.FileName, strings.ToLower(d.SHA256), StatusAwaiting,
		time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		_ = s.docs.Delete(doc.ID)
		return fmt.Errorf("registrar importação: %w", err)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// --- estado e confirmação ---

func (s *Service) State() (State, error) {
	st := State{Configured: s.getSetting(keyURL) != "" && s.getSetting(keyToken) != ""}
	s.mu.Lock()
	st.Syncing = s.syncing
	st.LastSync = s.lastSync
	st.LastError = s.lastError
	st.Unmatched = append([]Unmatched{}, s.unmatched...)
	s.mu.Unlock()

	rows, err := s.db.Query(`SELECT r.remote_id, COALESCE(r.document_id, ''), r.patient_id, COALESCE(p.name, ''),
			r.original_name, r.sha256, r.imported_at
		FROM remote_document_imports r LEFT JOIN patients p ON p.id = r.patient_id
		WHERE r.status = ? ORDER BY r.imported_at`, StatusAwaiting)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	st.Pending = []Pending{}
	for rows.Next() {
		var p Pending
		if err := rows.Scan(&p.RemoteID, &p.DocumentID, &p.PatientID, &p.PatientName, &p.OriginalName, &p.SHA256, &p.ImportedAt); err != nil {
			return st, err
		}
		st.Pending = append(st.Pending, p)
	}
	return st, rows.Err()
}

type ConfirmResult struct {
	RemoteID string `json:"remoteId"`
	Deleted  bool   `json:"deleted"`
	Error    string `json:"error,omitempty"`
}

// Confirm confere de novo cada arquivo local contra o hash e, se estiver
// íntegro, pede ao servidor para apagar a cópia de lá.
func (s *Service) Confirm(ctx context.Context, remoteIDs []string) []ConfirmResult {
	out := make([]ConfirmResult, 0, len(remoteIDs))
	for _, id := range remoteIDs {
		r := ConfirmResult{RemoteID: id}
		if err := s.confirmOne(ctx, id); err != nil {
			r.Error = err.Error()
			log.Printf("upload remoto: documento %s não apagado do servidor: %v", id, err)
		} else {
			r.Deleted = true
		}
		out = append(out, r)
	}
	return out
}

func (s *Service) confirmOne(ctx context.Context, remoteID string) error {
	var docID sql.NullString
	var hash, status string
	err := s.db.QueryRow(`SELECT document_id, sha256, status FROM remote_document_imports WHERE remote_id = ?`, remoteID).
		Scan(&docID, &hash, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("documento não encontrado")
	}
	if err != nil {
		return err
	}
	if status != StatusAwaiting {
		return errors.New("documento não está aguardando confirmação")
	}
	if !docID.Valid || docID.String == "" {
		return errors.New("o documento foi apagado do prontuário; a cópia do servidor foi mantida")
	}
	doc, err := s.docs.Get(docID.String)
	if err != nil {
		return errors.New("o documento não está mais no prontuário; a cópia do servidor foi mantida")
	}
	local, err := fileSHA256(s.docs.FullPath(doc))
	if err != nil {
		return fmt.Errorf("não consegui ler a cópia local: %w", err)
	}
	if !strings.EqualFold(local, hash) {
		return errors.New("a cópia local não confere com o hash; a cópia do servidor foi mantida")
	}

	resp, err := s.request(ctx, http.MethodDelete, "/api/v1/documentos/"+url.PathEscape(remoteID)+"?sha256="+url.QueryEscape(local))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("servidor respondeu %d", resp.StatusCode)
	}
	_, err = s.db.Exec(`UPDATE remote_document_imports SET status = ?, resolved_at = ? WHERE remote_id = ?`,
		StatusDeleted, time.Now().UTC().Format(time.RFC3339), remoteID)
	return err
}
