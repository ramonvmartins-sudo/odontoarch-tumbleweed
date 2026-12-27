package updater

import (
	"os"
	"path/filepath"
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
	if err := replaceFiles(dir, map[string]string{"a": filepath.Join(src, "a"), "b": filepath.Join(src, "b")}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a": "novo-a", "b": "novo-b", "a.old": "velho-a"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q (%v), esperado %q", name, got, err, want)
		}
	}
}
