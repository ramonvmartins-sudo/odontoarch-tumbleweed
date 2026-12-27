// Package applog grava o log do app em disco, numa pasta fixa por sistema
// operacional, para troubleshooting de bugs:
//
//   - Windows: C:\OdontoArch\logs
//   - Linux:   ~/.local/share/odontoarch/logs
//   - macOS:   ~/Library/Logs/OdontoArch
//
// O log é só local: nada é enviado para fora da máquina. Um arquivo por dia
// (odontoarch-AAAA-MM-DD.log), e arquivos com mais de 30 dias são apagados
// no início do app.
//
// Regra para quem escreve log neste projeto: não registrar dado de paciente
// (nome, CPF, telefone, conteúdo clínico, nome de arquivo enviado). IDs
// internos (UUIDs) podem aparecer.
package applog

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const keepDays = 30

// Dir devolve a pasta fixa de logs deste sistema operacional (sem criar).
func Dir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		return `C:\OdontoArch\logs`, nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Logs", "OdontoArch"), nil
	default:
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share", "odontoarch", "logs"), nil
	}
}

// dailyWriter escreve no arquivo do dia corrente e troca de arquivo quando
// a data muda (o app pode ficar aberto de um dia para o outro).
type dailyWriter struct {
	mu   sync.Mutex
	dir  string
	day  string
	file *os.File
}

func (w *dailyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	today := time.Now().Format("2006-01-02")
	if w.file == nil || w.day != today {
		if w.file != nil {
			_ = w.file.Close()
		}
		f, err := os.OpenFile(filepath.Join(w.dir, "odontoarch-"+today+".log"),
			os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			w.file = nil
			return 0, err
		}
		w.file = f
		w.day = today
	}
	return w.file.Write(p)
}

// bestEffort escreve em w mas sempre informa sucesso, para que uma saída
// que não existe (stderr de app GUI) não interrompa o io.MultiWriter.
type bestEffort struct{ w io.Writer }

func (b bestEffort) Write(p []byte) (int, error) {
	_, _ = b.w.Write(p)
	return len(p), nil
}

var (
	setupOnce sync.Once
	logDir    string
	writer    *dailyWriter
)

// Setup redireciona o pacote log padrão para stderr + arquivo do dia. Se a
// pasta não puder ser criada, o app segue logando só no stderr — falta de
// log nunca pode impedir o app de abrir.
func Setup(version string) {
	setupOnce.Do(func() {
		log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
		dir, err := Dir()
		if err == nil {
			err = os.MkdirAll(dir, 0o700)
		}
		if err != nil {
			log.Printf("log: não foi possível preparar a pasta de logs: %v", err)
			return
		}
		logDir = dir
		writer = &dailyWriter{dir: dir}
		// O arquivo vem primeiro e o stderr ignora erro: no Windows o app é
		// GUI e não tem stderr, e o io.MultiWriter para no primeiro writer
		// que falha — com o stderr na frente, nada chegava ao arquivo.
		log.SetOutput(io.MultiWriter(writer, bestEffort{os.Stderr}))
		removeOld(dir)
		log.Printf("==== OdontoArch %s iniciando (%s/%s, pid %d) ====", version, runtime.GOOS, runtime.GOARCH, os.Getpid())
	})
}

// Path devolve a pasta de logs em uso ("" se o log em arquivo não subiu).
func Path() string { return logDir }

// FileWriter devolve um writer que grava no log do dia sem passar pelo
// prefixo de data/hora do pacote log — usado para anexar saídas longas
// (ex: o build da atualização). Cai para io.Discard se o log não subiu.
func FileWriter() io.Writer {
	if writer == nil {
		return io.Discard
	}
	return writer
}

// RecoverAndLog deve ser chamado com defer no topo de goroutines e do main:
// registra o panic com o stack trace no log antes de deixar o processo
// cair (repanic), para o erro não se perder.
func RecoverAndLog(where string) {
	if r := recover(); r != nil {
		log.Printf("PANIC em %s: %v\n%s", where, r, debug.Stack())
		panic(r)
	}
}

func removeOld(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -keepDays)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				fmt.Fprintf(os.Stderr, "log: não apagou %s: %v\n", name, err)
			}
		}
	}
}
