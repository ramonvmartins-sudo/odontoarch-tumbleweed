package db

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// ApplyPendingRestore verifica se existe uma restauração de backup staged
// (por internal/backup.Service.StageRestore, ver /api/backup/restore) e, se
// houver, aplica antes de qualquer conexão com o banco ser aberta. Precisa
// ser chamada bem no início de main(), antes de Open() — trocar o arquivo do
// banco por baixo de uma conexão SQLite já aberta não é seguro, então a
// restauração só é aplicada no próximo start do app (o app se fecha depois
// de fazer o staging, ver handleSystemQuit).
//
// O estado anterior (banco + documentos) é preservado numa pasta
// "pre-restore-<timestamp>" em vez de apagado, como rede de segurança caso a
// restauração tenha sido engano.
func ApplyPendingRestore() error {
	stagingDir, err := restoreStagingPath()
	if err != nil {
		return err
	}
	readyMarker := filepath.Join(stagingDir, "READY")
	if _, err := os.Stat(readyMarker); err != nil {
		return nil // nada pendente
	}

	dbPath, err := DatabasePath()
	if err != nil {
		return err
	}
	docsDir, err := DocumentsDir()
	if err != nil {
		return err
	}
	dataDir, err := DataDir()
	if err != nil {
		return err
	}

	safetyDir := filepath.Join(dataDir, "pre-restore-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(safetyDir, 0o700); err != nil {
		return fmt.Errorf("preparar pasta de segurança: %w", err)
	}

	if info, statErr := os.Stat(dbPath); statErr == nil && !info.IsDir() {
		if err := os.Rename(dbPath, filepath.Join(safetyDir, "odontoarch.db")); err != nil {
			return fmt.Errorf("preservar banco atual: %w", err)
		}
	}
	// Os arquivos auxiliares do modo WAL não têm nenhum dado que não esteja
	// também no banco recém-preservado acima (só existem enquanto o
	// processo anterior estava rodando; ele já fechou pra chegar até aqui)
	// — só removê-los, sem precisar preservar.
	os.Remove(dbPath + "-wal")
	os.Remove(dbPath + "-shm")

	if info, statErr := os.Stat(docsDir); statErr == nil && info.IsDir() {
		if err := os.Rename(docsDir, filepath.Join(safetyDir, "documents")); err != nil {
			return fmt.Errorf("preservar documentos atuais: %w", err)
		}
	}

	if err := os.Rename(filepath.Join(stagingDir, "odontoarch.db"), dbPath); err != nil {
		return fmt.Errorf("aplicar banco restaurado: %w", err)
	}
	if info, statErr := os.Stat(filepath.Join(stagingDir, "documents")); statErr == nil && info.IsDir() {
		if err := os.Rename(filepath.Join(stagingDir, "documents"), docsDir); err != nil {
			return fmt.Errorf("aplicar documentos restaurados: %w", err)
		}
	}

	if err := os.RemoveAll(stagingDir); err != nil {
		log.Printf("restore: aviso — não foi possível limpar a pasta de staging: %v", err)
	}

	log.Printf("restore: backup restaurado com sucesso — estado anterior preservado em %s", safetyDir)
	return nil
}
