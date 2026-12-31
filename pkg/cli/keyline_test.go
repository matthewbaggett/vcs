package cli

import (
	"strings"
	"testing"
)

// The line after a sign-in speaks of this vault. A keyring can answer on the machine even when
// the key of the vault is in a file.
func TestSignedInLineSpeaksOfTheVault(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	g.env.Auth.System.Keyring = &memRing{down: true}
	v := g.env.Auth.System.Vault()
	if err := v.Put("session/git.example", "x", true); err != nil {
		t.Fatal(err)
	}
	env := g.env
	env.Vault = v
	saidSession(env, "git.example", "maria")
	got := g.err.String()
	if !strings.Contains(got, "The key of the vault is in a file") || strings.Contains(got, "This machine has no keyring") {
		t.Errorf("said %q", got)
	}
}
