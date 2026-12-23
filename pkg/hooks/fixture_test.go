package hooks_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestFixtureParses checks that the installed hk accepts the fixture. It skips on a machine
// with no hk.
func TestFixtureParses(t *testing.T) {
	hk, err := exec.LookPath("hk")
	if err != nil {
		t.Skip("hk is not on PATH")
	}

	fixture, err := os.ReadFile(filepath.Join("testdata", "hk.pkl"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hk.pkl"), fixture, 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(hk, "validate")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("hk validate: %v\n%s", err, out)
	}
}
