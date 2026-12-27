package documents

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

type Document struct {
	ID            string `json:"id"`
	PatientID     string `json:"patientId"`
	FilePath      string `json:"-"` // caminho relativo ao diretório de documentos, não exposto na API
	OriginalName  string `json:"originalName"`
	MimeType      string `json:"mimeType"`
	Phase         string `json:"phase"` // inicial | meio | final | contencao | "" (geral)
	CreatedBy     string `json:"createdBy,omitempty"`
	CreatedByName string `json:"createdByName,omitempty"`
	UploadedAt    string `json:"uploadedAt"`
}

var (
	ErrNotFound        = errors.New("documento não encontrado")
	ErrInvalidPhase    = errors.New("fase inválida")
	ErrUnsupportedType = errors.New("tipo de arquivo não suportado — envie apenas imagens (JPEG, PNG, GIF) ou PDF")
)

var validPhases = map[string]bool{
	"":          true,
	"inicial":   true,
	"meio":      true,
	"final":     true,
	"contencao": true,
}

// allowedMimeTypes restringe os uploads a formatos que o PDF do prontuário
// consegue embutir integralmente (ver internal/pdf/sections.go
// renderDocumentEntry) — imagem é desenhada como imagem, PDF é mesclado
// página a página. Qualquer outro tipo (docx, txt, etc.) não tem como ser
// exibido dentro do PDF gerado, então é melhor recusar no upload do que
// guardar um anexo que nunca aparece no prontuário impresso.
var allowedMimeTypes = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/gif":       true,
	"application/pdf": true,
}

type Service struct {
	db  *sql.DB
	dir string // diretório raiz onde os documentos ficam salvos
}

func NewService(db *sql.DB, documentsDir string) *Service {
	return &Service{db: db, dir: documentsDir}
}

func (s *Service) List(patientID string) ([]Document, error) {
	rows, err := s.db.Query(
		`SELECT d.id, d.patient_id, d.file_path, d.original_name, COALESCE(d.mime_type, ''), d.phase,
		        COALESCE(d.created_by, ''), COALESCE(cu.username, ''), d.uploaded_at
		 FROM documents d
		 LEFT JOIN users cu ON cu.id = d.created_by
		 WHERE d.patient_id = ? ORDER BY d.uploaded_at DESC`,
		patientID,
	)
	if err != nil {
		return nil, fmt.Errorf("listar documentos: %w", err)
	}
	defer rows.Close()

	docs := []Document{}
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.ID, &d.PatientID, &d.FilePath, &d.OriginalName, &d.MimeType, &d.Phase,
			&d.CreatedBy, &d.CreatedByName, &d.UploadedAt); err != nil {
			return nil, fmt.Errorf("ler documento: %w", err)
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

func (s *Service) Get(id string) (Document, error) {
	var d Document
	err := s.db.QueryRow(
		`SELECT d.id, d.patient_id, d.file_path, d.original_name, COALESCE(d.mime_type, ''), d.phase,
		        COALESCE(d.created_by, ''), COALESCE(cu.username, ''), d.uploaded_at
		 FROM documents d
		 LEFT JOIN users cu ON cu.id = d.created_by
		 WHERE d.id = ?`, id,
	).Scan(&d.ID, &d.PatientID, &d.FilePath, &d.OriginalName, &d.MimeType, &d.Phase,
		&d.CreatedBy, &d.CreatedByName, &d.UploadedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, fmt.Errorf("buscar documento: %w", err)
	}
	return d, nil
}

// FullPath retorna o caminho absoluto do arquivo no disco.
func (s *Service) FullPath(d Document) string {
	return filepath.Join(s.dir, d.FilePath)
}

// Upload copia o conteúdo para <documentsDir>/<patientID>/<data>/<uuid-ext>,
// mantendo o nome original só como metadado (evita qualquer risco de path
// traversal vindo do nome enviado pelo navegador). O tipo do arquivo é
// detectado pelos próprios bytes (não pelo Content-Type declarado pelo
// navegador, que não é confiável) e restrito a allowedMimeTypes.
func (s *Service) Upload(patientID, originalName, phase, createdBy string, content io.Reader) (Document, error) {
	if !validPhases[phase] {
		return Document{}, ErrInvalidPhase
	}

	sniff := make([]byte, 512)
	n, err := io.ReadFull(content, sniff)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Document{}, fmt.Errorf("ler arquivo: %w", err)
	}
	sniff = sniff[:n]
	mimeType := http.DetectContentType(sniff)
	if !allowedMimeTypes[mimeType] {
		return Document{}, ErrUnsupportedType
	}
	content = io.MultiReader(bytes.NewReader(sniff), content)

	ext := filepath.Ext(originalName)
	storedName := uuid.NewString() + ext

	dateFolder := time.Now().Format("2006-01-02")
	relDir := filepath.Join(patientID, dateFolder)
	relPath := filepath.Join(relDir, storedName)

	absDir := filepath.Join(s.dir, relDir)
	if err := os.MkdirAll(absDir, 0o700); err != nil {
		return Document{}, fmt.Errorf("criar diretório de documentos: %w", err)
	}

	absPath := filepath.Join(s.dir, relPath)
	out, err := os.OpenFile(absPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return Document{}, fmt.Errorf("criar arquivo: %w", err)
	}
	defer out.Close()

	if _, err := io.Copy(out, content); err != nil {
		os.Remove(absPath)
		return Document{}, fmt.Errorf("salvar arquivo: %w", err)
	}

	d := Document{
		ID:           uuid.NewString(),
		PatientID:    patientID,
		FilePath:     relPath,
		OriginalName: originalName,
		MimeType:     mimeType,
		Phase:        phase,
		CreatedBy:    createdBy,
		UploadedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	var createdByArg interface{}
	if d.CreatedBy != "" {
		createdByArg = d.CreatedBy
	}

	_, err = s.db.Exec(
		`INSERT INTO documents (id, patient_id, file_path, original_name, mime_type, phase, created_by, uploaded_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.PatientID, d.FilePath, d.OriginalName, d.MimeType, d.Phase, createdByArg, d.UploadedAt,
	)
	if err != nil {
		os.Remove(absPath)
		return Document{}, fmt.Errorf("registrar documento: %w", err)
	}
	return d, nil
}

func (s *Service) Delete(id string) error {
	d, err := s.Get(id)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM documents WHERE id = ?`, id); err != nil {
		return fmt.Errorf("excluir documento: %w", err)
	}
	_ = os.Remove(s.FullPath(d)) // arquivo órfão não é fatal, o registro já foi removido
	return nil
}
