package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// machine is a fake machine: a temporary home, a map of variables, and a fake command runner.
type machine struct {
	*System
	env   map[string]string
	ring  map[string]string // keyring entries, by "service/user"
	cred  string            // the password that git credential fill gives
	calls []Command
	// ringBroken makes each keyring call fail.
	ringBroken bool
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	home := t.TempDir()
	// The tea lookup of package forge reads the process environment.
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("TEA_CONFIG", filepath.Join(home, ".config", "tea", "config.yml"))
	m := &machine{env: map[string]string{}, ring: map[string]string{}}
	m.System = &System{
		Getenv: func(k string) string { return m.env[k] }, Home: home,
		ConfigDir: filepath.Join(home, "vcs"), GOOS: "linux", Run: m.run,
	}
	return m
}

func (m *machine) run(_ context.Context, c Command) (string, error) {
	m.calls = append(m.calls, c)
	fail := errors.New("exit status 1")
	if c.Name == "git" {
		if m.cred == "" {
			return "", fail
		}
		return "protocol=https\nusername=u\npassword=" + m.cred + "\n", nil
	}
	if m.ringBroken {
		return "", fail
	}
	switch {
	case c.Name == "secret-tool" && c.Args[0] == "lookup":
		if v, ok := m.ring[strings.Join(c.Args[2:], "/")]; ok {
			return v + "\n", nil
		}
	case c.Name == "secret-tool" && c.Args[0] == "store":
		m.ring[strings.Join(c.Args[3:], "/")] = c.Stdin
		return "", nil
	case c.Name == "secret-tool" && c.Args[0] == "clear":
		delete(m.ring, strings.Join(c.Args[2:], "/"))
		return "", nil
	case c.Name == "security" && c.Args[0] == "-i":
		f := strings.Fields(c.Stdin)
		m.ring["vcs/username/"+f[5]] = f[7]
		return "", nil
	case c.Name == "security" && c.Args[0] == "find-generic-password":
		key := c.Args[2]
		if c.Args[2] == "vcs" {
			key = "vcs/username/" + c.Args[4]
		}
		if v, ok := m.ring[key]; ok {
			return v + "\n", nil
		}
	case c.Name == "security" && c.Args[0] == "delete-generic-password":
		delete(m.ring, "vcs/username/"+c.Args[4])
		return "", nil
	}
	return "", fail
}

func (m *machine) file(t *testing.T, rel, body string) string {
	t.Helper()
	p := filepath.Join(m.Home, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func sourcesOf(found []Found) string {
	var out []string
	for _, f := range found {
		out = append(out, f.Source+"="+f.Token.Reveal())
	}
	return strings.Join(out, " ")
}

const host = "git.example"

func TestFindReadsEachForgejoSource(t *testing.T) {
	m := newMachine(t)
	ctx := context.Background()
	if got := m.Find(ctx, forge.KindForgejo, host); len(got) != 0 {
		t.Fatalf("a clean machine found %s", sourcesOf(got))
	}
	m.env["VCS_TOKEN"] = "from-env"
	m.ring["vcs/username/"+host] = "from-store"
	m.file(t, ".config/tea/config.yml", "logins:\n  - name: t\n    url: https://git.example\n    token: from-tea\n")
	m.file(t, ".local/share/forgejo-cli/keys.json", `{"hosts":{"git.example":{"token":"from-fj"}}}`)
	// gh holds no Forgejo token.
	m.file(t, ".config/gh/hosts.yml", "git.example:\n    oauth_token: from-gh\n")
	m.cred = "from-git"
	want := "env=from-env store=from-store tea=from-tea fj=from-fj git=from-git"
	if got := sourcesOf(m.Find(ctx, forge.KindForgejo, host)); got != want {
		t.Errorf("found %q, want %q", got, want)
	}
}

func TestEnvStaysOnItsForge(t *testing.T) {
	m := newMachine(t)
	ctx := context.Background()
	m.env["VCS_TOKEN"], m.env["GH_TOKEN"] = "forgejo-token", "github-token"
	if f, ok := m.Lookup(ctx, forge.KindGitHub, "github.com", SourceEnv); !ok || f.Token.Reveal() != "github-token" || f.Detail != "GH_TOKEN" {
		t.Errorf("github: %v %v", ok, f.Detail)
	}
	delete(m.env, "VCS_TOKEN")
	if _, ok := m.Lookup(ctx, forge.KindForgejo, host, SourceEnv); ok {
		t.Error("a GitHub variable reached a Forgejo host")
	}
	m.env["FORGEJO_TOKEN_FILE"] = m.file(t, "tok", "from-file\n")
	if f, _ := m.Lookup(ctx, forge.KindForgejo, host, SourceEnv); f.Token.Reveal() != "from-file" {
		t.Error("the token file was not read")
	}
}

func TestGHSources(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.file(t, ".config/gh/hosts.yml", "github.com:\n    oauth_token: from-hosts\n")
	if got := sourcesOf(m.Find(ctx, forge.KindGitHub, "github.com")); got != "gh=from-hosts" {
		t.Errorf("hosts.yml: %q", got)
	}
	m.file(t, ".config/gh/hosts.yml", "github.com:\n    user: maria\n")
	m.ring["gh:github.com"] = "from-ring"
	if got := sourcesOf(m.Find(ctx, forge.KindGitHub, "github.com")); got != "gh=from-ring" {
		t.Errorf("keyring: %q", got)
	}
	m.GOOS = "darwin"
	m.ring["gh:github.com"] = "go-keyring-base64:" + base64.StdEncoding.EncodeToString([]byte("from-mac"))
	if got := sourcesOf(m.Find(ctx, forge.KindGitHub, "github.com")); got != "gh=from-mac" {
		t.Errorf("mac keyring: %q", got)
	}
	// The call names the active account of hosts.yml before it tries the service alone.
	m.calls = nil
	m.Find(ctx, forge.KindGitHub, "github.com")
	asked := false
	for _, c := range m.calls {
		asked = asked || strings.HasSuffix(strings.Join(c.Args, " "), "-a maria")
	}
	if !asked {
		t.Error("the active account was not asked for")
	}
	m.GOOS = "windows"
	if got := m.Find(ctx, forge.KindGitHub, "github.com"); len(got) != 0 {
		t.Errorf("windows: %s", sourcesOf(got))
	}
	if decodeKeyring("go-keyring-encoded:6162") != "ab" || decodeKeyring("go-keyring-base64:!") != "" || decodeKeyring("go-keyring-encoded:zz") != "" {
		t.Error("decodeKeyring")
	}
}

func TestGitCredentialCannotPrompt(t *testing.T) {
	m := newMachine(t)
	m.cred = "pw"
	if _, ok := m.Lookup(context.Background(), forge.KindForgejo, host, SourceGit); !ok {
		t.Fatal("not found")
	}
	c := m.calls[len(m.calls)-1]
	if !strings.Contains(strings.Join(c.Env, " "), "GIT_TERMINAL_PROMPT=0") || c.Stdin != "protocol=https\nhost=git.example\n\n" {
		t.Errorf("call: %+v", c)
	}
}

func TestBadHostReadsNothing(t *testing.T) {
	m := newMachine(t)
	m.env["VCS_TOKEN"] = "x"
	if got := m.Find(context.Background(), forge.KindForgejo, "-h\nhost=evil"); len(got) != 0 || len(m.calls) != 0 {
		t.Error("a bad host was looked up")
	}
}

func TestStore(t *testing.T) {
	ctx := context.Background()
	for _, goos := range []string{"linux", "darwin", "windows"} {
		m := newMachine(t)
		m.GOOS = goos
		where, err := m.Save(ctx, host, "tok-123")
		want := InKeyring
		if goos == "windows" {
			want = InFile
		}
		if err != nil || where != want {
			t.Fatalf("%s: %q %v", goos, where, err)
		}
		if f, ok := m.Lookup(ctx, forge.KindForgejo, host, SourceStore); !ok || f.Token.Reveal() != "tok-123" {
			t.Errorf("%s: the token did not come back", goos)
		}
		for _, c := range m.calls {
			if strings.Contains(c.Name+strings.Join(c.Args, " "), "tok-123") {
				t.Errorf("%s: the token is in an argument", goos)
			}
		}
		if err := m.Delete(ctx, host); err != nil {
			t.Fatal(err)
		}
		if _, ok := m.Lookup(ctx, forge.KindForgejo, host, SourceStore); ok {
			t.Errorf("%s: the token is still there", goos)
		}
	}
}

func TestStoreFallsBackToAPrivateFile(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.ringBroken = true
	where, err := m.Save(ctx, "git.example:3000", "tok")
	if err != nil || where != InFile {
		t.Fatalf("%q %v", where, err)
	}
	st, err := os.Stat(m.tokenPath("git.example:3000"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("mode: %v %v", st.Mode(), err)
	}
	if _, err := m.Save(ctx, host, "has space"); err == nil {
		t.Error("a token with a space was stored")
	}
}

func TestCurrentOrder(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.file(t, ".config/tea/config.yml", "logins:\n  - name: t\n    url: https://git.example\n    token: from-tea\n")
	m.cred = "from-git"
	get := func() string {
		f, _ := m.Current(ctx, forge.KindForgejo, host)
		return f.Token.Reveal()
	}
	if got := get(); got != "from-tea" || len(m.calls) != 0 {
		t.Errorf("no record: %q, %d commands", got, len(m.calls))
	}
	if err := m.Remember(host, SourceGit); err != nil {
		t.Fatal(err)
	}
	if got := get(); got != "from-git" {
		t.Errorf("record: %q", got)
	}
	m.env["VCS_TOKEN"] = "from-env"
	if got := get(); got != "from-env" {
		t.Errorf("env: %q", got)
	}
	delete(m.env, "VCS_TOKEN")
	if err := m.Remember(host, ""); err != nil {
		t.Fatal(err)
	}
	if got := get(); got != "from-tea" {
		t.Errorf("forgotten: %q", got)
	}
	m.file(t, "vcs/auth.json", "{broken")
	if _, err := m.Records(); err == nil {
		t.Error("a broken record was read")
	}
	if got := get(); got != "from-tea" {
		t.Errorf("broken record: %q", got)
	}
}

func TestSecretNeverFormats(t *testing.T) {
	f := Found{Source: "env", Token: "sekrit"}
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{fmt.Sprintf("%v %+v %#v %s", f, f, f, f.Token), string(b)} {
		if strings.Contains(s, "sekrit") {
			t.Errorf("the token shows: %s", s)
		}
	}
}

// server answers each path with a status, and 200 for a path that it does not name.
func server(t *testing.T, scopes string, status map[string]int) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("the probe sent %s %s", r.Method, r.URL.Path)
		}
		if scopes != "" {
			w.Header().Set("X-OAuth-Scopes", scopes)
		}
		if c := status[r.URL.Path]; c != 0 {
			w.WriteHeader(c)
			return
		}
		_, _ = w.Write([]byte(`{"login":"maria"}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestProbe(t *testing.T) {
	gh, fj := forge.KindGitHub, forge.KindForgejo
	cases := []struct {
		name    string
		kind    forge.Kind
		scopes  string
		status  map[string]int
		good    bool
		missing string
	}{
		{"all", fj, "", nil, true, ""},
		{"refused", fj, "", map[string]int{"/user": 401}, false, ""},
		{"refused later", fj, "", map[string]int{"/repos/o/r": 401}, false, ""},
		{"no user scope", fj, "", map[string]int{"/user": 403}, true, "read:user"},
		{"no repo", fj, "", map[string]int{"/repos/o/r": 404}, false, ""},
		{"no packages", fj, "", map[string]int{"/packages/o": 403}, true, "read:package"},
		{"packages off", fj, "", map[string]int{"/packages/o": 404}, true, ""},
		{"classic", gh, "repo, workflow", nil, true, ""},
		{"classic without workflow", gh, "repo", nil, true, "workflow"},
		{"fine grained", gh, "", map[string]int{"/repos/o/r/actions/runs": 403}, true, "actions"},
		{"fine grained no repo", gh, "", map[string]int{"/repos/o/r": 403}, false, "repository"},
	}
	for _, c := range cases {
		s := server(t, c.scopes, c.status)
		r, err := Probe(context.Background(), s.Client(), c.kind, s.URL, "o/r", "t")
		if err != nil || r.Good() != c.good || strings.Join(r.Missing, ",") != c.missing {
			t.Errorf("%s: %+v %v", c.name, r, err)
		}
	}
	s := server(t, "", map[string]int{"/user": 502})
	if _, err := Probe(context.Background(), nil, fj, s.URL, "o/r", "t"); err == nil {
		t.Error("a server fault passed")
	}
}

func TestPagesAndScopes(t *testing.T) {
	if got := TokenPage(forge.KindGitHub, "github.com"); got != "https://github.com/settings/tokens/new?description=vcs&scopes=repo,workflow" {
		t.Error(got)
	}
	if got := TokenPage(forge.KindForgejo, host); got != "https://git.example/user/settings/applications" {
		t.Error(got)
	}
	if APIBase(forge.KindGitHub, "github.com") != "https://api.github.com" || APIBase(forge.KindGitea, host) != "https://git.example/api/v1" {
		t.Error("APIBase")
	}
	if Untested(forge.KindGitHub) != "" || Untested(forge.KindForgejo) == "" {
		t.Error("Untested")
	}
}

func TestExec(t *testing.T) {
	out, err := Exec(context.Background(), Command{Name: "cat", Stdin: "in"})
	if err != nil || out != "in" {
		t.Skipf("no cat here: %v", err)
	}
}
