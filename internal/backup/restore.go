package backup

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrInvalidBackup = errors.New("arquivo de backup inválido — não contém odontoarch.db")

// StageRestore valida e extrai um .zip de backup (gerado por WriteZip) para
// o diretório de staging. A restauração só é aplicada de fato no próximo
// start do app (ver internal/db.ApplyPendingRestore) — trocar o banco de
// dados por baixo de uma conexão SQLite já aberta não é seguro, então o app
// precisa fechar e reabrir para concluir (ver handleSystemQuit em
// internal/httpapi).
func (s *Service) StageRestore(file multipart.File, size int64) error {
	zr, err := zip.NewReader(file, size)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidBackup, err)
	}

	hasDB := false
	for _, f := range zr.File {
		if f.Name == "odontoarch.db" {
			hasDB = true
			break
		}
	}
	if !hasDB {
		return ErrInvalidBackup
	}

	// Limpa qualquer staging anterior (ex: uma tentativa que ficou pela
	// metade) antes de começar a extrair a nova.
	if err := os.RemoveAll(s.restoreStagingDir); err != nil {
		return fmt.Errorf("limpar staging anterior: %w", err)
	}
	if err := os.MkdirAll(s.restoreStagingDir, 0o700); err != nil {
		return fmt.Errorf("criar diretório de staging: %w", err)
	}

	stagingRoot := filepath.Clean(s.restoreStagingDir)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		// Só reconhece o formato exato gerado por WriteZip — qualquer outra
		// entrada dentro do zip é ignorada.
		if f.Name != "odontoarch.db" && !strings.HasPrefix(f.Name, "documents/") {
			continue
		}

		dest := filepath.Join(stagingRoot, filepath.FromSlash(f.Name))
		if dest != stagingRoot && !strings.HasPrefix(dest, stagingRoot+string(os.PathSeparator)) {
			continue // proteção contra zip slip (entrada tentando escapar do staging)
		}

		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return fmt.Errorf("criar diretório: %w", err)
		}
		if err := extractZipFile(f, dest); err != nil {
			return fmt.Errorf("extrair %s: %w", f.Name, err)
		}
	}

	// O marcador é escrito por último de propósito: só um staging com READY
	// é considerado completo por ApplyPendingRestore — evita aplicar um
	// backup parcialmente extraído se o processo for interrompido no meio.
	if err := os.WriteFile(filepath.Join(s.restoreStagingDir, "READY"), []byte(time.Now().Format(time.RFC3339)), 0o600); err != nil {
		return fmt.Errorf("finalizar staging: %w", err)
	}
	return nil
}

func extractZipFile(f *zip.File, dest string) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, src)
	return err
}
