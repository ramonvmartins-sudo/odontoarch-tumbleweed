package backup

import (
	"archive/zip"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type Service struct {
	db                *sql.DB
	documentsDir      string
	restoreStagingDir string
}

func NewService(db *sql.DB, documentsDir, restoreStagingDir string) *Service {
	return &Service{db: db, documentsDir: documentsDir, restoreStagingDir: restoreStagingDir}
}

// WriteZip escreve um backup completo (snapshot consistente do banco +
// todos os anexos de documentos) no writer fornecido.
func (s *Service) WriteZip(w io.Writer) error {
	zw := zip.NewWriter(w)
	defer zw.Close()

	if err := s.addDatabase(zw); err != nil {
		return err
	}
	return s.addDocuments(zw)
}

// addDatabase usa VACUUM INTO para gerar um snapshot consistente do banco
// (seguro mesmo com o app em uso, diferente de copiar o arquivo .db direto,
// que poderia pegar o banco em meio a uma escrita com WAL ativo).
func (s *Service) addDatabase(zw *zip.Writer) error {
	tmpFile, err := os.CreateTemp("", "odontoarch-backup-*.db")
	if err != nil {
		return fmt.Errorf("criar arquivo temporário: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	if err := os.Remove(tmpPath); err != nil {
		return fmt.Errorf("preparar arquivo temporário: %w", err)
	}
	defer os.Remove(tmpPath)

	if _, err := s.db.Exec("VACUUM INTO ?", tmpPath); err != nil {
		return fmt.Errorf("gerar snapshot do banco: %w", err)
	}

	src, err := os.Open(tmpPath)
	if err != nil {
		return fmt.Errorf("abrir snapshot do banco: %w", err)
	}
	defer src.Close()

	dst, err := zw.Create("odontoarch.db")
	if err != nil {
		return fmt.Errorf("criar entrada do banco no zip: %w", err)
	}
	_, err = io.Copy(dst, src)
	return err
}

func (s *Service) addDocuments(zw *zip.Writer) error {
	err := filepath.Walk(s.documentsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(s.documentsDir, path)
		if err != nil {
			return err
		}
		dst, err := zw.Create(filepath.Join("documents", rel))
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(dst, src)
		return err
	})
	if os.IsNotExist(err) {
		return nil // ainda não há nenhum documento anexado
	}
	return err
}
