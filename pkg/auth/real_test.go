package auth

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func realSystem(t *testing.T) *System {
	t.Helper()
	dir := t.TempDir()
	return &System{Getenv: os.Getenv, Home: dir, ConfigDir: filepath.Join(dir, "vcs"), Keyring: OSKeyring{}, Run: Exec}
}

// The real git reads a fixture helper, and asks a person nothing when there is no helper.
func TestRealGitCredential(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	s := realSystem(t)
	t.Chdir(s.Home) // no config of this repository applies
	config := filepath.Join(s.Home, "gitconfig")
	t.Setenv("HOME", s.Home)
	t.Setenv("XDG_CONFIG_HOME", s.Home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	write := func(body string) {
		if err := os.WriteFile(config, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	if _, ok := s.Lookup(context.Background(), forge.KindForgejo, "vcs-test.invalid", SourceGit); ok {
		t.Error("git found a password with no helper")
	}
	write("[credential]\n\thelper = \"!f() { echo username=u; echo password=fixture-pw; }; f\"\n")
	f, ok := s.Lookup(context.Background(), forge.KindForgejo, "vcs-test.invalid", SourceGit)
	if !ok || f.Token.Reveal() != "fixture-pw" {
		t.Errorf("the helper was not read: %v", ok)
	}
}

// The real keyring module stores, reads, and deletes an entry. This test writes to the keyring of
// the D-Bus session that runs it, so it needs VCS_KEYRING_TEST=1. Run it under dbus-run-session
// with a Secret Service of its own, never on the session of a person.
func TestRealKeyring(t *testing.T) {
	if os.Getenv("VCS_KEYRING_TEST") != "1" {
		t.Skip("set VCS_KEYRING_TEST=1 on a private D-Bus session")
	}
	ctx := context.Background()
	s := realSystem(t)
	const host = "vcs-test.invalid"
	where, err := s.Save(ctx, host, "fixture-token-1")
	if err != nil || where != InKeyring {
		t.Fatalf("save: %q %v", where, err)
	}
	if where, err = s.Save(ctx, host, "fixture-token-2"); err != nil || where != InKeyring {
		t.Fatalf("replace: %q %v", where, err)
	}
	if where, err = s.Save(ctx, RepoKey(host, "o/r"), "fixture-repo"); err != nil || where != InKeyring {
		t.Fatalf("repo key: %q %v", where, err)
	}
	t.Cleanup(func() { _ = s.Delete(ctx, RepoKey(host, "o/r")) })
	if f, ok := s.Lookup(ctx, forge.KindForgejo, host, SourceStore); !ok || f.Token.Reveal() != "fixture-token-2" {
		t.Fatalf("lookup: %v", ok)
	}
	if err := s.Delete(ctx, host); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Lookup(ctx, forge.KindForgejo, host, SourceStore); ok {
		t.Error("the entry is still there")
	}

	// gh keeps one entry for each account. hosts.yml names the active one.
	store := func(user, secret string) {
		if err := (OSKeyring{}).Set("gh:"+host, user, secret); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = (OSKeyring{}).Delete("gh:"+host, user) })
	}
	store("old-account", "fixture-old")
	store("maria", "fixture-active")
	hosts := filepath.Join(s.Home, ".config", "gh", "hosts.yml")
	if err := writePrivate(hosts, []byte(host+":\n    user: maria\n")); err != nil {
		t.Fatal(err)
	}
	s.Getenv = func(k string) string {
		if k == "GH_CONFIG_DIR" {
			return filepath.Dir(hosts)
		}
		return ""
	}
	f, ok := s.Lookup(ctx, forge.KindGitHub, host, SourceGH)
	if !ok || !strings.HasSuffix(f.Token.Reveal(), "active") {
		t.Errorf("gh: found the entry of another account, or none: %v", ok)
	}
}
