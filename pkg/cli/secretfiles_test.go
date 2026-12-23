package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/session"
)

// memRing is a keyring in memory. down makes it answer as a machine with no keyring service.
type memRing struct {
	entries map[string]string
	down    bool
}

var errNoService = errors.New("no service answers org.freedesktop.secrets")

func (m *memRing) Get(_, user string) (string, error) {
	if v, ok := m.entries[user]; ok && !m.down {
		return v, nil
	}
	return "", errNoService
}

func (m *memRing) Set(_, user, secret string) error {
	if m.down {
		return errNoService
	}
	if m.entries == nil {
		m.entries = map[string]string{}
	}
	m.entries[user] = secret
	return nil
}

func (m *memRing) Delete(_, user string) error {
	if m.down {
		return errNoService
	}
	delete(m.entries, user)
	return nil
}

func tokenFiles(g *authRig) []string {
	files, _ := filepath.Glob(filepath.Join(g.env.Auth.System.ConfigDir, "tokens", "*"))
	return files
}

// With no keyring, setup asks before it writes a file, and a no writes nothing.
func TestSetupAsksBeforeItWritesAFile(t *testing.T) {
	// The answers: open the page, the choices are ready, no file.
	g := newAuthRig(t, "\n\nn\n", true, "pasted-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	g.pasted = []string{"pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitFail || len(tokenFiles(g)) != 0 {
		t.Fatalf("%d %v %q", code, tokenFiles(g), g.err.String())
	}
	for _, want := range []string{"Write that file? [y/N]", "no encryption", errNoService.Error(), filepath.Join("tokens", "git.example%2Fo%2Fr")} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}

	g = newAuthRig(t, "\n\ny\nn\n", true, "pasted-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	g.pasted = []string{"pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitOK || len(tokenFiles(g)) != 1 {
		t.Fatalf("%d %v %q", code, tokenFiles(g), g.err.String())
	}
	if !strings.Contains(g.err.String(), "Kept in:     "+tokenFiles(g)[0]) {
		t.Errorf("the summary gives no path: %q", g.err.String())
	}
}

// --yes accepts the file, and prints its path and the warning.
func TestSetupYesWritesTheFileAndSaysSo(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	g.vars["VCS_TOKEN"] = "env-token"
	if code := g.run(t, "auth", "setup", "--yes"); code != ExitOK || len(tokenFiles(g)) != 1 {
		t.Fatalf("%d %v %q", code, tokenFiles(g), g.err.String())
	}
	for _, want := range []string{tokenFiles(g)[0], "no encryption", errNoService.Error()} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}
}

// Status tells the keyring from the file, and lists each secret file. The source column stays.
func TestStatusListsSecretFiles(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	ring := &memRing{down: true}
	g.env.Auth.System.Keyring = ring
	g.vars["VCS_TOKEN"] = "env-token"
	g.run(t, "auth", "setup", "--yes")
	delete(g.vars, "VCS_TOKEN")
	cfg := g.env.Auth.System.ConfigDir
	if err := session.Save(cfg, "other.example", "session", "cookie-value"); err != nil {
		t.Fatal(err)
	}
	file := tokenFiles(g)[0]
	if code := g.run(t, "auth", "status"); code != ExitOK || !strings.Contains(g.out.String(), "\tstore\t") {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	for _, want := range []string{"the token is in the file " + file, "  " + file + "\n", "  " + session.Path(cfg, "other.example") + "\n"} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}
	if strings.Contains(g.out.String()+g.err.String(), "cookie-value") {
		t.Error("status printed a cookie")
	}

	// With a keyring later, a new setup moves the token there.
	ring.down = false
	if code := g.run(t, "auth", "setup", "--yes"); code != ExitOK || len(tokenFiles(g)) != 0 || ring.entries["git.example"] != "env-token" {
		t.Fatalf("move: %d %v %q", code, tokenFiles(g), g.err.String())
	}
	if g.run(t, "auth", "status"); !strings.Contains(g.err.String(), "the token is in the system keyring") {
		t.Errorf("keyring: %q", g.err.String())
	}
}

func TestLogoutDeletesBothCopies(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	ring := &memRing{}
	g.env.Auth.System.Keyring = ring
	g.vars["VCS_TOKEN"] = "env-token"
	g.run(t, "auth", "setup", "--yes")
	// A file from a day with no keyring is still there.
	path := g.env.Auth.System.TokenFile("git.example")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("env-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := g.run(t, "auth", "logout"); code != ExitOK || len(tokenFiles(g)) != 0 || len(ring.entries) != 0 {
		t.Errorf("%d %v %v", code, tokenFiles(g), len(ring.entries))
	}
}
