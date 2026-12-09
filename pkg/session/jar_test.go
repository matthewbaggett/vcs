package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const jar = "# Netscape HTTP Cookie File\n" +
	"git.example\tFALSE\t/\tFALSE\t0\tother\tnope\n" +
	"#HttpOnly_git.example\tFALSE\t/\tFALSE\t0\ti_like_gitea\told\n" +
	"git.example\tFALSE\t/\tFALSE\t0\ti_like_forgejo\tnewer\n"

// A jar that vcs-session.sh saved still gives a session. FORGEJO_SESSION_JAR names it. The last
// cookie with a known name wins, and a cookie of another name is ignored.
func TestLoadFallsBackToAScriptJar(t *testing.T) {
	p := filepath.Join(t.TempDir(), "session.jar")
	if err := os.WriteFile(p, []byte(jar), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FORGEJO_SESSION_JAR", p)
	name, value, err := Load(t.TempDir(), "git.example")
	if err != nil || name != "i_like_forgejo" || value != "newer" {
		t.Errorf("got %q %q %v", name, value, err)
	}
}

// The JSON session of vcs wins over a jar.
func TestTheJSONSessionBeatsTheJar(t *testing.T) {
	p := filepath.Join(t.TempDir(), "session.jar")
	if err := os.WriteFile(p, []byte(jar), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FORGEJO_SESSION_JAR", p)
	dir := t.TempDir()
	if err := Save(dir, "git.example", "session", "mine"); err != nil {
		t.Fatal(err)
	}
	if name, value, err := Load(dir, "git.example"); err != nil || name != "session" || value != "mine" {
		t.Errorf("got %q %q %v", name, value, err)
	}
}

// No JSON session, no jar, or a jar with no known cookie gives ErrNoSession.
func TestNoJarGivesNoSession(t *testing.T) {
	t.Setenv("FORGEJO_SESSION_JAR", filepath.Join(t.TempDir(), "absent.jar"))
	if _, _, err := Load(t.TempDir(), "git.example"); !errors.Is(err, ErrNoSession) {
		t.Errorf("absent jar: %v", err)
	}
	p := filepath.Join(t.TempDir(), "other.jar")
	if err := os.WriteFile(p, []byte("git.example\tFALSE\t/\tFALSE\t0\tother\tnope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FORGEJO_SESSION_JAR", p)
	if _, _, err := Load(t.TempDir(), "git.example"); !errors.Is(err, ErrNoSession) {
		t.Errorf("jar with no known cookie: %v", err)
	}
}
