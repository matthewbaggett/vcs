package auth

import (
	"context"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// A server that the user did not choose gets no token of the environment.
func TestAnUnknownServerGetsNoToken(t *testing.T) {
	m := newMachine(t)
	ctx := context.Background()
	m.env["VCS_TOKEN"] = "secret-value"
	m.file(t, ".netrc", "default login u password p\n")
	if f, ok := m.Current(ctx, forge.KindForgejo, "evil.example", "o/r"); ok {
		t.Errorf("evil.example got a token from %s", f.Source)
	}
	if got := sourcesOf(m.Find(ctx, forge.KindForgejo, "evil.example", "o/r")); got != "" {
		t.Errorf("found %q", got)
	}
	why := m.Withheld(ctx, forge.KindForgejo, "evil.example", "o/r")
	if !strings.Contains(why, "VCS_HOST=evil.example") || strings.Contains(why, "secret-value") {
		t.Errorf("why = %q", why)
	}
	if m.Withheld(ctx, forge.KindGitHub, "github.com", "o/r") != "" {
		t.Error("the rule reached GitHub")
	}
}

func TestEachWayToChooseAServer(t *testing.T) {
	ctx := context.Background()
	for name, choose := range map[string]func(*testing.T, *machine){
		"VCS_HOST":  func(_ *testing.T, m *machine) { m.env["VCS_HOST"] = "other.example, GIT.example:3000" },
		"CI server": func(_ *testing.T, m *machine) { m.env["GITHUB_SERVER_URL"] = "https://git.example" },
		"netrc": func(t *testing.T, m *machine) {
			m.file(t, ".netrc", "machine git.example login u password p\n")
		},
		"tea": func(t *testing.T, m *machine) {
			t.Setenv("TEA_CONFIG", m.file(t, "tea.yml", "logins:\n  - name: t\n    url: https://git.example\n    token: x\n"))
		},
		"fj": func(t *testing.T, m *machine) {
			m.file(t, ".local/share/forgejo-cli/keys.json", `{"hosts":{"git.example":{"token":"x"}}}`)
		},
		"a stored key": func(t *testing.T, m *machine) {
			if err := m.SaveKeyring(ctx, "git.example", Secret("x")); err != nil {
				t.Fatal(err)
			}
			if err := m.Remember("git.example", SourceStore); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("TEA_CONFIG", "/no/such/file")
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", "")
			m := newMachine(t)
			if m.Chosen(ctx, "git.example", "o/r") {
				t.Fatal("chosen before the user did anything")
			}
			choose(t, m)
			if !m.Chosen(ctx, "git.example", "o/r") {
				t.Error("not chosen")
			}
			if m.Chosen(ctx, "evil.example", "o/r") {
				t.Error("another server is chosen too")
			}
		})
	}
}
