package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// After a sign-out, vcs reads no session of that server from the old jar. Other servers keep
// theirs.
func TestRemoveTakesTheSessionOutOfTheOldJar(t *testing.T) {
	p := filepath.Join(t.TempDir(), "session.jar")
	body := jar + "#HttpOnly_.git.example\tTRUE\t/\tFALSE\t0\tpersistent\tkeep-me-signed-in\n" +
		"other.example\tFALSE\t/\tFALSE\t0\tsession\tstays\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FORGEJO_SESSION_JAR", p)
	v := testVault(t.TempDir())
	if err := Remove(v, "git.example:3000"); err != nil {
		t.Fatal(err)
	}
	if _, val, err := Load(v, "git.example"); !errors.Is(err, ErrNoSession) {
		t.Errorf("still signed in with %q %v", val, err)
	}
	if _, val, err := Load(v, "other.example"); err != nil || val != "stays" {
		t.Errorf("other.example: %q %v", val, err)
	}
	left, err := os.ReadFile(p)
	if err != nil || strings.Contains(string(left), "keep-me-signed-in") {
		t.Errorf("jar: %q %v", left, err)
	}
	// A second sign-out, and one with no jar, change nothing.
	if err := Remove(v, "git.example"); err != nil {
		t.Error(err)
	}
	t.Setenv("FORGEJO_SESSION_JAR", filepath.Join(t.TempDir(), "absent.jar"))
	if err := Remove(v, "git.example"); err != nil {
		t.Error(err)
	}
}
