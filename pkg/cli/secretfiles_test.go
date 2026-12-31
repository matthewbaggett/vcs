package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// stored lists the names that the vault of the rig holds.
func stored(t *testing.T, g *authRig) []string {
	t.Helper()
	names, err := g.env.Auth.System.Vault().Names()
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// With no keyring, setup asks before it keeps a token with a key file, and a no writes nothing.
func TestSetupAsksBeforeItUsesAKeyFile(t *testing.T) {
	// The answers: open the page, the choices are ready, no key file.
	g := newAuthRig(t, "\n\nn\n", true, "pasted-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	g.pasted = []string{"pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitFail || len(stored(t, g)) != 0 {
		t.Fatalf("%d %v %q", code, stored(t, g), g.err.String())
	}
	for _, want := range []string{"Keep the token that way? [y/N]", "secrets.vault", "can read both files", errNoService.Error()} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}

	g = newAuthRig(t, "\n\ny\nn\n", true, "pasted-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	g.pasted = []string{"pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitOK || len(stored(t, g)) != 1 {
		t.Fatalf("%d %v %q", code, stored(t, g), g.err.String())
	}
	if !strings.Contains(g.err.String(), "Kept in:     the vault "+g.env.Auth.System.Vault().Path()) {
		t.Errorf("the summary gives no path: %q", g.err.String())
	}
}

// --yes accepts the key file, and prints the vault and the warning.
func TestSetupYesUsesAKeyFileAndSaysSo(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	g.vars["VCS_TOKEN"] = "env-token"
	if code := g.run(t, "auth", "setup", "--yes"); code != ExitOK || len(stored(t, g)) != 1 {
		t.Fatalf("%d %v %q", code, stored(t, g), g.err.String())
	}
	v := g.env.Auth.System.Vault()
	for _, want := range []string{v.Path(), v.KeyPlace(), "can read", errNoService.Error()} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}
}

// Status uses an old file and leaves it. Setup moves the old files into the vault. Status then
// says where the token and the key are, and lists each secret by name. A later setup moves the
// key to the keyring.
func TestStatusListsSecrets(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	ring := &memRing{down: true}
	g.env.Auth.System.Keyring = ring
	cfg := g.env.Auth.System.ConfigDir
	token, cookie := filepath.Join(cfg, "tokens", "git.example"), filepath.Join(cfg, "session.other.example.json")
	writeSecret(t, token, "env-token\n")
	writeSecret(t, cookie, `{"host":"other.example","name":"session","i_like_gitea":"cookie-value"}`)
	v := g.env.Auth.System.Vault()
	g.run(t, "auth", "status")
	for _, want := range []string{"An earlier vcs wrote these files", token, cookie} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}
	for _, old := range []string{token, cookie} {
		if _, err := os.Stat(old); err != nil {
			t.Errorf("status moved an old file: %v", err)
		}
	}
	g.vars["VCS_TOKEN"] = "env-token"
	g.run(t, "auth", "setup", "--yes")
	delete(g.vars, "VCS_TOKEN")
	if code := g.run(t, "auth", "status"); code != ExitOK || !strings.Contains(g.out.String(), "\tstore\t") {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	for _, want := range []string{"the token is in the vault " + v.Path(), "its key is in the file " + v.KeyPlace(), "  token of git.example\n"} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}
	if all := g.out.String() + g.err.String(); strings.Contains(all, "cookie-value") || strings.Contains(all, "env-token") {
		t.Error("status printed a secret")
	}
	if _, err := os.Stat(token); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: %v", token, err)
	}
	// A token write leaves the session of an earlier vcs, which reads no vault.
	if _, err := os.Stat(cookie); err != nil {
		t.Errorf("setup moved the session file: %v", err)
	}

	ring.down = false
	g.vars["VCS_TOKEN"] = "env-token"
	if code := g.run(t, "auth", "setup", "--yes"); code != ExitOK || v.KeyPlace() != "the system keyring" {
		t.Fatalf("move: %d %q %q", code, v.KeyPlace(), g.err.String())
	}
	delete(g.vars, "VCS_TOKEN")
	if g.run(t, "auth", "status"); !strings.Contains(g.err.String(), "its key is in the system keyring") {
		t.Errorf("keyring: %q", g.err.String())
	}
}

// A lost key is an error that auth status and logout report, and the vault stays.
func TestStatusAndLogoutWithALostKey(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	g.vars["VCS_TOKEN"] = "env-token"
	g.run(t, "auth", "setup", "--yes")
	delete(g.vars, "VCS_TOKEN")
	v := g.env.Auth.System.Vault()
	if err := os.RemoveAll(v.KeyDir); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"status", "logout"} {
		if code := g.run(t, "auth", verb); code != ExitFail || !strings.Contains(g.err.String(), "cannot open its vault") {
			t.Errorf("%s: %d %q", verb, code, g.err.String())
		}
	}
	if _, err := os.Stat(v.Path()); err != nil {
		t.Error(err)
	}
}

func writeSecret(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLogoutDeletesBothCopies(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	ring := &memRing{}
	g.env.Auth.System.Keyring = ring
	g.vars["VCS_TOKEN"] = "env-token"
	g.run(t, "auth", "setup", "--yes")
	// A keyring entry and a file of an earlier vcs are still there.
	ring.entries["git.example"] = "env-token"
	writeSecret(t, filepath.Join(g.env.Auth.System.ConfigDir, "tokens", "git.example"), "env-token\n")
	if code := g.run(t, "auth", "logout"); code != ExitOK || len(stored(t, g)) != 0 || len(ring.entries) != 0 {
		t.Errorf("%d %v %v %q", code, stored(t, g), len(ring.entries), g.err.String())
	}
}
