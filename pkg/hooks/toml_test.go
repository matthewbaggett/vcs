package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

// A dotted key is TOML 1.0, and mise reads it.
func TestTOMLReadersTakeADottedKey(t *testing.T) {
	m, err := parseMise("[settings]\npipx.uvx = true\n\n[tools]\ngo = \"1.27\"\n")
	if err != nil || len(m.Tools) != 1 {
		t.Fatalf("mise: %v, %+v", err, m.Tools)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".vcs.toml"), []byte("checks.gofmt = \"off\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadSwitches(dir)
	if err != nil || got["gofmt"] != switchOff {
		t.Fatalf(".vcs.toml: %v, %v", err, got)
	}
}
