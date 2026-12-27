package db

import (
	"os"
	"path/filepath"
	"runtime"
)

const appDirName = "odontoarch"

// DataDir retorna o diretório de dados do usuário para o app, seguindo a
// convenção de cada SO:
//   - Linux:   $XDG_DATA_HOME/odontoarch ou ~/.local/share/odontoarch
//   - Windows: %APPDATA%\odontoarch
//   - macOS:   ~/Library/Application Support/odontoarch
func DataDir() (string, error) {
	var base string

	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("APPDATA")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support")
	default: // linux e demais unix
		base = os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".local", "share")
		}
	}

	dir := filepath.Join(base, appDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// DocumentsDir retorna a pasta onde os anexos de pacientes são armazenados,
// organizada como <DataDir>/documents/<patient_id>/<arquivo>.
func DocumentsDir() (string, error) {
	dataDir, err := DataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(dataDir, "documents")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// ReportsDir retorna a pasta onde relatórios gerados automaticamente (ex:
// consumo semanal de estoque) são arquivados como backup local, organizada
// como <DataDir>/reports/<categoria>.
func ReportsDir(category string) (string, error) {
	dataDir, err := DataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(dataDir, "reports", category)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// LogoDir retorna a pasta onde a logomarca da clínica (papel timbrado) é
// guardada — um único arquivo para o consultório todo, não por paciente.
func LogoDir() (string, error) {
	dataDir, err := DataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(dataDir, "branding")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// WhatsAppSessionDir retorna a pasta onde as credenciais de autenticação do
// WhatsApp (sidecar Baileys) ficam salvas — dado sensível (equivale a estar
// logado no WhatsApp Web), por isso 0o700 como todo o resto deste arquivo.
func WhatsAppSessionDir() (string, error) {
	dataDir, err := DataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(dataDir, "whatsapp", "session")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// WhatsAppMediaDir retorna a pasta onde ficam as mídias trocadas no chat do
// WhatsApp (enviadas e recebidas), organizada como
// <DataDir>/whatsapp/media/<incoming|outgoing>/<arquivo>.
func WhatsAppMediaDir() (string, error) {
	dataDir, err := DataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(dataDir, "whatsapp", "media")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// restoreStagingPath calcula (sem criar) o caminho da pasta de staging de
// restauração de backup — usado tanto por RestoreStagingDir (que cria, para
// internal/backup.Service extrair o .zip nela) quanto por
// ApplyPendingRestore (que só verifica se existe, no início do app, antes
// de abrir o banco).
func restoreStagingPath() (string, error) {
	dataDir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "restore-staging"), nil
}

// RestoreStagingDir retorna (criando) a pasta onde um backup enviado para
// restauração é extraído antes de ser aplicado — ver ApplyPendingRestore.
func RestoreStagingDir() (string, error) {
	dir, err := restoreStagingPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// DatabasePath retorna o caminho completo do arquivo SQLite.
func DatabasePath() (string, error) {
	dataDir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "odontoarch.db"), nil
}
