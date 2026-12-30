package updater

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v1.2.0", "v1.1.9", true},
		{"v1.2.0", "v1.2.0", false},
		{"v1.1.0", "v1.2.0", false},
		{"v2.0.0", "v1.99.99", true},
		{"1.0.1", "v1.0.0", true},
		{"v1.0.1-rc1", "v1.0.0", true},
		{"estranha", "v1.0.0", true},
	}
	for _, c := range cases {
		if got := isNewer(c.latest, c.current); got != c.want {
			t.Errorf("isNewer(%q, %q) = %v, esperado %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestReplaceFiles(t *testing.T) {
	dir := t.TempDir()
	src := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a"), []byte("velho-a"), 0o755)
	os.WriteFile(filepath.Join(src, "a"), []byte("novo-a"), 0o755)
	os.WriteFile(filepath.Join(src, "b"), []byte("novo-b"), 0o755)
	if err := replaceFiles(dir, map[string]string{"a": filepath.Join(src, "a"), "b": filepath.Join(src, "b")}, nil, nil); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a": "novo-a", "b": "novo-b", "a.old": "velho-a"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q (%v), esperado %q", name, got, err, want)
		}
	}
}

// O .old da troca anterior preso (no Windows, um sidecar que sobrou de um
// crash rodando a partir dele): pede para liberar e, se continuar preso,
// guarda o atual com outro nome em vez de falhar a atualização.
func TestReplaceFilesOldPreso(t *testing.T) {
	dir := t.TempDir()
	src := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a"), []byte("velho-a"), 0o755)
	os.WriteFile(filepath.Join(dir, "a.old"), []byte("muito-velho"), 0o755)
	os.WriteFile(filepath.Join(src, "a"), []byte("novo-a"), 0o755)

	preso := filepath.Join(dir, "a.old")
	origRemove, origRename := removeFile, renameFile
	t.Cleanup(func() { removeFile, renameFile = origRemove, origRename })
	removeFile = func(p string) error {
		if p == preso {
			return errors.New("Access is denied")
		}
		return os.Remove(p)
	}
	renameFile = func(from, to string) error {
		if to == preso || from == preso {
			return errors.New("Access is denied")
		}
		return os.Rename(from, to)
	}

	liberou := 0
	var passos []string
	logf := func(f string, a ...any) { passos = append(passos, f) }
	if err := replaceFiles(dir, map[string]string{"a": filepath.Join(src, "a")}, logf, func() { liberou++ }); err != nil {
		t.Fatal(err)
	}
	if liberou != 1 {
		t.Fatalf("deveria pedir para liberar o .old preso uma vez, pediu %d", liberou)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a")); string(got) != "novo-a" {
		t.Fatalf("a = %q, esperado novo-a", got)
	}
	alts, _ := filepath.Glob(filepath.Join(dir, "a.old-*"))
	if len(alts) != 1 {
		t.Fatalf("deveria guardar o atual com outro nome, achei %v", alts)
	}
	if got, _ := os.ReadFile(alts[0]); string(got) != "velho-a" {
		t.Fatalf("%s = %q, esperado velho-a", alts[0], got)
	}
	if !strings.Contains(strings.Join(passos, "|"), "continua preso") {
		t.Fatalf("passo do .old preso deveria ir para o log: %v", passos)
	}
}
