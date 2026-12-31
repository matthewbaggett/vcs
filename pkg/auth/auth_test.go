package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// ring is a fake keyring, by "service/user". A broken one refuses each call.
type ring struct {
	entries map[string]string
	broken  bool
}

func (r *ring) Get(service, user string) (string, error) {
	if v, ok := r.entries[service+"/"+user]; ok && !r.broken {
		return v, nil
	}
	return "", errors.New("not found")
}

func (r *ring) Set(service, user, secret string) error {
	if r.broken {
		return errors.New("locked")
	}
	r.entries[service+"/"+user] = secret
	return nil
}

func (r *ring) Delete(service, user string) error {
	delete(r.entries, service+"/"+user)
	return nil
}

// machine is a fake machine: a temporary home, a map of variables, a fake keyring, and a fake
// git.
type machine struct {
	*System
	env   map[string]string
	ring  *ring
	cred  string // the password that git credential fill gives
	calls []Command
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	home := t.TempDir()
	// The tea lookup of package forge reads the process environment.
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("TEA_CONFIG", filepath.Join(home, ".config", "tea", "config.yml"))
	m := &machine{env: map[string]string{}, ring: &ring{entries: map[string]string{}}}
	m.System = &System{
		Getenv: func(k string) string { return m.env[k] }, Home: home,
		ConfigDir: filepath.Join(home, "vcs"), Keyring: m.ring, Run: m.run,
	}
	return m
}

func (m *machine) run(_ context.Context, c Command) (string, error) {
	m.calls = append(m.calls, c)
	if c.Name == "git" && c.Args[0] == "credential" && m.cred != "" {
		return "protocol=https\nusername=u\npassword=" + m.cred + "\n", nil
	}
	return "", errors.New("exit status 1")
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
	if got := m.Find(ctx, forge.KindForgejo, host, ""); len(got) != 0 {
		t.Fatalf("a clean machine found %s", sourcesOf(got))
	}
	m.env["VCS_TOKEN"] = "from-env"
	m.ring.entries["vcs/"+host] = "from-store"
	m.file(t, ".config/tea/config.yml", "logins:\n  - name: t\n    url: https://git.example\n    token: from-tea\n")
	m.file(t, ".local/share/forgejo-cli/keys.json", `{"hosts":{"git.example":{"token":"from-fj"}}}`)
	// gh holds no Forgejo token.
	m.file(t, ".config/gh/hosts.yml", "git.example:\n    oauth_token: from-gh\n")
	m.cred = "from-git"
	want := "env=from-env store=from-store tea=from-tea fj=from-fj git=from-git"
	if got := sourcesOf(m.Find(ctx, forge.KindForgejo, host, "")); got != want {
		t.Errorf("found %q, want %q", got, want)
	}
}

func TestEnvStaysOnItsForge(t *testing.T) {
	m := newMachine(t)
	ctx := context.Background()
	m.env["VCS_TOKEN"], m.env["GH_TOKEN"] = "forgejo-token", "github-token"
	m.env["VCS_HOST"] = host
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
	if got := sourcesOf(m.Find(ctx, forge.KindGitHub, "github.com", "")); got != "gh=from-hosts" {
		t.Errorf("hosts.yml: %q", got)
	}
	m.file(t, ".config/gh/hosts.yml", "github.com:\n    user: maria\n")
	m.ring.entries["gh:github.com/"] = "from-active"
	if got := sourcesOf(m.Find(ctx, forge.KindGitHub, "github.com", "")); got != "gh=from-active" {
		t.Errorf("keyring: %q", got)
	}
	m.ring.entries["gh:github.com/maria"] = "from-maria"
	if got := sourcesOf(m.Find(ctx, forge.KindGitHub, "github.com", "")); got != "gh=from-maria" {
		t.Errorf("the named account: %q", got)
	}
	m.Keyring = nil
	if got := m.Find(ctx, forge.KindGitHub, "github.com", ""); len(got) != 0 {
		t.Errorf("no keyring: %s", sourcesOf(got))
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
	if got := m.Find(context.Background(), forge.KindForgejo, "-h\nhost=evil", "o/r"); len(got) != 0 || len(m.calls) != 0 {
		t.Error("a bad host was looked up")
	}
}

func TestStore(t *testing.T) {
	ctx := context.Background()
	for _, broken := range []bool{false, true} {
		for _, key := range []string{host, "git.example:3000", RepoKey(host, "o/r")} {
			m := newMachine(t)
			m.ring.broken = broken
			where, err := m.Save(ctx, key, "tok-123")
			want := InKeyring
			if broken {
				want = m.Vault().KeyPlace()
			}
			if err != nil || where != want {
				t.Fatalf("%s: %q %v", key, where, err)
			}
			if tok, _ := m.fromStore(ctx, key); strings.TrimSpace(tok) != "tok-123" {
				t.Errorf("%s: the token did not come back", key)
			}
			if m.Place(ctx, key) != InVault {
				t.Errorf("%s: place %q", key, m.Place(ctx, key))
			}
			if err := m.Delete(ctx, key); err != nil {
				t.Fatal(err)
			}
			if tok, _ := m.fromStore(ctx, key); tok != "" {
				t.Errorf("%s: the token is still there", key)
			}
		}
	}
	m := newMachine(t)
	for _, key := range []string{"", "h/../x", "h/o/r/s", "-x", "h/o/.."} {
		if _, err := m.Save(ctx, key, "tok"); err == nil {
			t.Errorf("%q was stored", key)
		}
		if err := m.Delete(ctx, key); err != nil {
			t.Error(err)
		}
	}
}

func TestCurrentOrder(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.file(t, ".config/tea/config.yml", "logins:\n  - name: t\n    url: https://git.example\n    token: from-tea\n")
	get := func() string {
		f, _ := m.Current(ctx, forge.KindForgejo, host, "")
		return f.Token.Reveal()
	}
	m.ring.entries["vcs/"+host] = "from-store"
	if got := get(); got != "from-tea" || len(m.calls) != 0 {
		t.Errorf("no record: %q, %d commands", got, len(m.calls))
	}
	if err := m.Remember(host, SourceTea); err != nil {
		t.Fatal(err)
	}
	if got := get(); got != "from-store" {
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

// A release up to v0.0.16 cannot read the vault, and a newer one deletes the old token files
// after it moves them. So a GitHub verb can find no token of its own while gh holds one.
func TestCurrentFallsBackToGH(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.file(t, ".config/gh/hosts.yml", "github.com:\n  oauth_token: from-gh\n")
	f, ok := m.Current(ctx, forge.KindGitHub, "github.com", "owner/name")
	if !ok || f.Source != SourceGH || f.Token.Reveal() != "from-gh" {
		t.Fatalf("lost token: %v %q %q", ok, f.Source, f.Token.Reveal())
	}
	for _, c := range m.calls {
		if c.Name != "git" || c.Args[0] == "credential" {
			t.Errorf("ran %s %v", c.Name, c.Args)
		}
	}
	if _, ok := m.Current(ctx, forge.KindForgejo, "github.com", ""); ok {
		t.Error("the gh token went to a Forgejo driver")
	}
	if _, err := m.Save(ctx, "github.com", "from-store"); err != nil {
		t.Fatal(err)
	}
	if err := m.Remember("github.com", SourceGH); err != nil {
		t.Fatal(err)
	}
	if f, _ := m.Current(ctx, forge.KindGitHub, "github.com", ""); f.Token.Reveal() != "from-store" {
		t.Errorf("the stored token lost to gh: %q", f.Source)
	}
}

// checkout makes a real git repository and points the machine at it, with no config of a person.
func checkout(t *testing.T, m *machine) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := filepath.Join(m.Home, "repo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Chdir(dir)
	m.Run = Exec
	if _, err := m.git(context.Background(), "init", "--quiet"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRepoKey(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	dir := checkout(t, m)
	m.ring.entries["vcs/"+RepoKey(host, "o/r")] = "from-repo"
	get := func(repo string) string {
		f, _ := m.Current(ctx, forge.KindForgejo, host, repo)
		return f.Source + " " + f.Token.Reveal()
	}
	if got := get("o/r"); got != " " {
		t.Errorf("a key with no pointer was read: %q", got)
	}
	if err := m.PointRepo(ctx, host, "o/r"); err != nil {
		t.Fatal(err)
	}
	if got := get("o/r"); got != "repo from-repo" {
		t.Errorf("pointed: %q", got)
	}
	if got := sourcesOf(m.Find(ctx, forge.KindForgejo, host, "o/r")); got != "repo=from-repo" {
		t.Errorf("find: %q", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, RepoFileName))
	if err != nil || strings.Contains(string(data), "from-repo") {
		t.Errorf("the file: %q %v", data, err)
	}
	status, err := m.git(ctx, "status", "--porcelain", "--untracked-files=all")
	if err != nil || status != "" {
		t.Errorf("git sees the file: %q %v", status, err)
	}
	// A pointer at the key of another repository or host counts for nothing.
	for _, bad := range []string{`{"git.example":"git.example/o/other"}`, `{"git.example":"git.example"}`, `{broken`} {
		if err := os.WriteFile(filepath.Join(dir, RepoFileName), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := get("o/r"); got != " " {
			t.Errorf("%s: %q", bad, got)
		}
	}
	if err := m.PointRepo(ctx, host, "o/r"); err == nil {
		t.Error("a broken file was overwritten")
	}
	if err := os.Remove(filepath.Join(dir, RepoFileName)); err != nil {
		t.Fatal(err)
	}
	if err := m.PointRepo(ctx, host, "o/.."); err == nil {
		t.Error("a bad name was written")
	}
	if err := m.PointRepo(ctx, host, "o/r"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := m.PointRepo(ctx, host, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, RepoFileName)); !os.IsNotExist(err) {
		t.Error("the empty file stays")
	}
}

func TestRepoFileNeedsIgnore(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	dir := checkout(t, m)
	// A rule of the project takes the file back out of the ignore list.
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("!"+RepoFileName+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.PointRepo(ctx, host, "o/r"); err == nil {
		t.Error("a file that git would commit was written")
	}
	t.Chdir(m.Home)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(m.Home))
	if err := m.PointRepo(ctx, host, "o/r"); err == nil {
		t.Error("written outside a checkout")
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

func TestWider(t *testing.T) {
	answer := func(body string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/repos/search" || r.URL.Path == "/user/repos" {
				_, _ = w.Write([]byte(body))
				return
			}
			_, _ = w.Write([]byte(`{"login":"maria"}`))
		}))
		t.Cleanup(s.Close)
		return s
	}
	item := func(name string, private bool) string {
		return fmt.Sprintf(`{"full_name":%q,"private":%v}`, name, private)
	}
	only := item("o/r", true) + "," + item("x/public", false)
	cases := []struct{ name, list, want string }{
		{"the repository only", only, ""},
		{"the owner", only + "," + item("o/two", true), "it reaches 1 more private repository of o"},
		{"a full page", strings.TrimSuffix(strings.Repeat(item("o/two", true)+",", 100), ","), "it reaches at least 100 more private repositories of o"},
		{"others", only + "," + item("o/two", true) + "," + item("x/y", true), "it reaches 2 more private repositories, 1 of them outside o"},
	}
	for _, c := range cases {
		for kind, body := range map[forge.Kind]string{forge.KindGitHub: "[" + c.list + "]", forge.KindForgejo: `{"data":[` + c.list + `]}`} {
			s := answer(body)
			r, err := Probe(context.Background(), s.Client(), kind, s.URL, "o/r", "t")
			if err != nil || r.Wider != c.want || r.OwnerWide != (c.want != "") {
				t.Errorf("%s %s: %q %v", kind, c.name, r.Wider, err)
			}
		}
	}
	s := server(t, "repo, workflow", nil)
	if r, err := Probe(context.Background(), s.Client(), forge.KindGitHub, s.URL, "o/r", "t"); err != nil || !strings.Contains(r.Wider, "classic") {
		t.Errorf("classic: %q %v", r.Wider, err)
	}
	r := Report{Missing: []string{"read:user", "write:issue", "read:package"}}
	if got := strings.Join(r.ForRepo(forge.KindForgejo).Missing, ","); got != "write:issue" {
		t.Errorf("ForRepo: %q", got)
	}
	if got := len(r.ForRepo(forge.KindGitHub).Missing); got != 3 {
		t.Errorf("ForRepo on GitHub: %d", got)
	}
}

func TestPagesAndScopes(t *testing.T) {
	if got := TokenPage(forge.KindGitHub, "github.com", ""); got != "https://github.com/settings/tokens/new?description=vcs&scopes=repo,workflow" {
		t.Error(got)
	}
	want := "https://github.com/settings/personal-access-tokens/new?actions=write&contents=write&description=vcs+for+o%2Fr" +
		"&expires_in=90&issues=write&name=vcs+r&pull_requests=write&target_name=o&workflows=write"
	if got := TokenPage(forge.KindGitHub, "github.com", "o/r"); got != want {
		t.Error(got)
	}
	long := TokenPage(forge.KindGitHub, "github.com", "o/"+strings.Repeat("a", 60))
	if !strings.Contains(long, "name=vcs+"+strings.Repeat("a", 36)+"&") {
		t.Error(long)
	}
	if got := TokenPage(forge.KindForgejo, host, "o/r"); got != "https://git.example/user/settings/applications" {
		t.Error(got)
	}
	if !strings.Contains(PickRepo(forge.KindGitHub, "o/r"), "o/r") || !strings.Contains(PickRepo(forge.KindForgejo, "o/r"), "version 15") {
		t.Error("PickRepo")
	}
	if len(Scopes(forge.KindForgejo, true)) != 2 || len(Scopes(forge.KindGitHub, true)) != 5 {
		t.Error("Scopes")
	}
	hub := APIBase(forge.KindGitHub, "github.com")
	tea := APIBase(forge.KindGitea, host)
	wantHub := "https://api.github.com"
	wantTea := "https://git.example/api/v1"
	if hub != wantHub || tea != wantTea {
		t.Error("APIBase")
	}
	if Untested(forge.KindGitHub, false) != "" || Untested(forge.KindForgejo, false) == "" || Untested(forge.KindGitHub, true) == "" {
		t.Error("Untested")
	}
}

func TestExec(t *testing.T) {
	out, err := Exec(context.Background(), Command{Name: "cat", Stdin: "in"})
	if err != nil || out != "in" {
		t.Skipf("no cat here: %v", err)
	}
}

func TestOwnerKey(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.ring.entries["vcs/"+OwnerKey(host, "o/r")] = "from-owner"
	get := func(repo string) string {
		f, _ := m.Current(ctx, forge.KindForgejo, host, repo)
		return f.Source + " " + f.Token.Reveal()
	}
	if got := get("o/r"); got != " " {
		t.Errorf("a key with no record was read: %q", got)
	}
	if err := m.Remember(OwnerKey(host, "o/r"), SourceOwner); err != nil {
		t.Fatal(err)
	}
	if got := get("o/other"); got != "owner from-owner" {
		t.Errorf("another repository of the owner: %q", got)
	}
	if got := get("x/r"); got != " " {
		t.Errorf("another owner: %q", got)
	}
	if got := sourcesOf(m.Find(ctx, forge.KindForgejo, host, "o/r")); got != "owner=from-owner" {
		t.Errorf("find: %q", got)
	}
}

// A read leaves a token that an earlier vcs kept in the keyring. A save moves it into the
// vault, when the keyring can hold the key of the vault. It never moves to a vault whose key is
// in a file.
func TestAKeyringTokenMovesIntoTheVault(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t)
	m.ring.entries["vcs/"+host] = "old-entry"
	if tok, where := m.fromStore(ctx, host); tok != "old-entry" || where != InKeyring {
		t.Fatalf("%q %q", tok, where)
	}
	if m.ring.entries["vcs/"+host] != "old-entry" || m.Vault().KeyPlace() != "" {
		t.Fatal("a read moved the keyring entry")
	}
	if err := m.SaveKeyring(ctx, host, "old-entry"); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.ring.entries["vcs/"+host]; ok || m.Vault().KeyPlace() != InKeyring {
		t.Errorf("entry %v, key %q", ok, m.Vault().KeyPlace())
	}
	if tok, where := m.fromStore(ctx, host); tok != "old-entry" || where != InVault {
		t.Errorf("again: %q %q", tok, where)
	}

	m = newMachine(t)
	m.ring.broken = true
	if _, err := m.Save(ctx, "other.example", "t"); err != nil {
		t.Fatal(err)
	}
	m.ring.broken = false
	m.ring.entries["vcs/"+host] = "old-entry"
	if tok, where := m.fromStore(ctx, host); tok != "old-entry" || where != InKeyring {
		t.Errorf("%q %q", tok, where)
	}
	if m.ring.entries["vcs/"+host] != "old-entry" {
		t.Error("the keyring entry is gone")
	}
}
