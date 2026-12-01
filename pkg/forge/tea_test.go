package forge

import (
	"os"
	"path/filepath"
	"testing"
)

const teaFixture = `logins:
    - name: other
      url: https://forge.example
      token: made-up-other
      default: false
      user: alice
    - name: first
      url: https://git.example.test
      token: made-up-first
      default: false
    - name: chosen
      url: "https://git.example.test"
      token: 'made-up-default'
      default: true
    - name: empty
      url: https://empty.example
      token: ""
preferences:
    editor: false
`

func TestParseTeaToken(t *testing.T) {
	cases := []struct{ host, want string }{
		{"forge.example", "made-up-other"},
		{"git.example.test", "made-up-default"},
		{"GIT.EXAMPLE.TEST", "made-up-default"},
		{"empty.example", ""},
		{"missing.example", ""},
	}
	for _, c := range cases {
		if got := parseTeaToken(teaFixture, c.host); got != c.want {
			t.Errorf("host %q: got %q, want %q", c.host, got, c.want)
		}
	}
	if got := parseTeaToken("", "x"); got != "" {
		t.Errorf("empty config gave %q", got)
	}
}

func TestParseTeaTokenFirstWhenNoDefault(t *testing.T) {
	cfg := "logins:\n  - name: a\n    url: https://h.example\n    token: made-up-a\n  - name: b\n    url: https://h.example\n    token: made-up-b\n"
	if got := parseTeaToken(cfg, "h.example"); got != "made-up-a" {
		t.Errorf("got %q", got)
	}
}

func TestTeaTokenReadsTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte(teaFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEA_CONFIG", path)
	if got := TeaToken("git.example.test"); got != "made-up-default" {
		t.Errorf("got %q", got)
	}
	// The read leaves the file as it was.
	after, _ := os.ReadFile(path)
	if string(after) != teaFixture {
		t.Error("TeaToken changed the config file")
	}
	t.Setenv("TEA_CONFIG", filepath.Join(dir, "missing.yml"))
	if got := TeaToken("git.example.test"); got != "" {
		t.Errorf("missing file gave %q", got)
	}
}

func TestForgejoTokenOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(teaFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEA_CONFIG", path)
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if got := ForgejoToken(get, "git.example.test"); got != "made-up-default" {
		t.Errorf("tea login: got %q", got)
	}
	env["VCS_TOKEN"] = "made-up-env"
	if got := ForgejoToken(get, "git.example.test"); got != "made-up-env" {
		t.Errorf("VCS_TOKEN must win: got %q", got)
	}
}

// FORGEJO_TOKEN_FILE names a file that holds the token. VCS_TOKEN comes first.
func TestForgejoTokenReadsTheTokenFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(p, []byte("  filetoken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"FORGEJO_TOKEN_FILE": p}
	get := func(k string) string { return env[k] }
	if got := ForgejoToken(get, "git.example"); got != "filetoken" {
		t.Errorf("got %q, want filetoken", got)
	}
	env["VCS_TOKEN"] = "direct"
	if got := ForgejoToken(get, "git.example"); got != "direct" {
		t.Errorf("got %q, want direct", got)
	}
}

// FORGEJO_TEA_LOGIN picks one login by name, even when another login is the default.
func TestForgejoTokenPicksTheNamedTeaLogin(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(p, []byte(teaFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEA_CONFIG", p)
	env := map[string]string{"FORGEJO_TEA_LOGIN": "first"}
	get := func(k string) string { return env[k] }
	if got := ForgejoToken(get, "git.example.test"); got != "made-up-first" {
		t.Errorf("named login: got %q, want made-up-first", got)
	}
	env["FORGEJO_TEA_LOGIN"] = "no-such-login"
	if got := ForgejoToken(get, "git.example.test"); got != "made-up-default" {
		t.Errorf("unknown name falls back to the default login: got %q", got)
	}
	delete(env, "FORGEJO_TEA_LOGIN")
	if got := ForgejoToken(get, "git.example.test"); got != "made-up-default" {
		t.Errorf("no name: got %q", got)
	}
	if got := parseTeaLogin(teaFixture, "git.example.test", "other"); got != "" {
		t.Errorf("a login of another host must not match: %q", got)
	}
}
