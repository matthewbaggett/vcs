package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/forge"
)

// authRig is a fake machine and a fake forge for the auth verbs. The server accepts the tokens
// of good, and refuses every other one.
type authRig struct {
	env      Env
	vars     map[string]string
	out, err bytes.Buffer
	pasted   []string
	opened   []string
	pointer  string // the per-repo file
	noGit    bool
}

func newAuthRig(t *testing.T, stdin string, terminal bool, good ...string) *authRig {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("TEA_CONFIG", filepath.Join(home, "tea.yml"))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, g := range good {
			if r.Header.Get("Authorization") == "token "+g {
				// A token with "wide" in its name reaches a second repository of the owner.
				if r.URL.Path == "/repos/search" && strings.Contains(g, "wide") {
					_, _ = w.Write([]byte(`{"data":[{"full_name":"o/two","private":true}]}`))
					return
				}
				_, _ = w.Write([]byte(`{"login":"maria"}`))
				return
			}
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(s.Close)
	// VCS_HOST makes the home server a chosen one, so that VCS_TOKEN reaches it.
	g := &authRig{vars: map[string]string{"VCS_HOST": "git.example"}}
	sys := &auth.System{
		Getenv: func(k string) string { return g.vars[k] }, Home: home, ConfigDir: filepath.Join(home, "vcs"),
	}
	common := filepath.Join(home, "repo", ".git")
	g.pointer = filepath.Join(home, "repo", auth.RepoFileName)
	sys.Keyring = &memRing{}
	// A fake git: it names the git directory of a checkout, and ignores every file.
	sys.Run = func(_ context.Context, c auth.Command) (string, error) {
		switch {
		case c.Name == "git" && c.Args[0] == "rev-parse" && !g.noGit:
			return common + "\n", os.MkdirAll(filepath.Dir(common), 0o700)
		case c.Name == "git" && c.Args[0] == "-C":
			return "", nil
		}
		return "", io.EOF
	}
	g.env = Env{
		Stdout: &g.out, Stderr: &g.err, Stdin: strings.NewReader(stdin), IsTerminal: terminal,
		ConfigDir: sys.ConfigDir, Getenv: sys.Getenv,
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		Exec: func(_ context.Context, _ string, _ []string, stdout, _ io.Writer) int {
			_, _ = io.WriteString(stdout, "origin\thttps://git.example/o/r.git (fetch)\nbackup\t/srv/r.git (fetch)\n")
			return 0
		},
		ReadPassword: func() (string, error) {
			if len(g.pasted) == 0 {
				return "", nil
			}
			p := g.pasted[0]
			g.pasted = g.pasted[1:]
			return p, nil
		},
		Auth: &AuthEnv{
			System: sys, HTTP: s.Client(),
			Kind:    func(string) (forge.Kind, error) { return forge.KindForgejo, nil },
			APIBase: func(forge.Kind, string) string { return s.URL },
			Open:    func(u string) error { g.opened = append(g.opened, u); return nil },
		},
	}
	return g
}

func (g *authRig) run(t *testing.T, args ...string) int {
	t.Helper()
	g.out.Reset()
	g.err.Reset()
	code := Run(context.Background(), args, g.env)
	for _, tok := range []string{"env-token", "pasted-token", "bad-token"} {
		if strings.Contains(g.out.String()+g.err.String(), tok) {
			t.Errorf("vcs %v printed a token", args)
		}
	}
	return code
}

func TestAuthSetupTakesAFoundToken(t *testing.T) {
	g := newAuthRig(t, "y\n", true, "env-token")
	g.vars["VCS_TOKEN"] = "env-token"
	if code := g.run(t, "auth", "setup"); code != ExitOK || g.out.String() != "git.example\tenv\tready as maria\n" {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	if len(g.opened) != 0 {
		t.Error("a browser opened for a token that works")
	}
	if code := g.run(t, "auth", "status"); code != ExitOK || g.out.String() != "git.example\tforgejo\tenv\tready as maria\n" {
		t.Errorf("status: %d %q", code, g.out.String())
	}
	// The copy serves after the variable goes away.
	delete(g.vars, "VCS_TOKEN")
	if code := g.run(t, "auth", "status"); code != ExitOK || !strings.Contains(g.out.String(), "\tstore\t") {
		t.Errorf("after the variable: %d %q %q", code, g.out.String(), g.err.String())
	}
}

func TestAuthSetupYesNeedsNoTerminal(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	g.vars["VCS_TOKEN"] = "env-token"
	if code := g.run(t, "auth", "setup"); code != ExitFail || !strings.Contains(g.err.String(), "--yes") {
		t.Errorf("without --yes: %d %q", code, g.err.String())
	}
	if code := g.run(t, "auth", "setup", "--yes"); code != ExitOK {
		t.Errorf("--yes: %d %q", code, g.err.String())
	}
}

func TestAuthSetupPaste(t *testing.T) {
	// No token is on the machine. The first paste is wrong. The answers: open the page, the
	// Enter after the choices, and no web session.
	g := newAuthRig(t, "\n\nn\n", true, "pasted-token")
	g.pasted = []string{"bad-token", "pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitOK || g.out.String() != "git.example\trepo\tready as maria\n" {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	if data, err := os.ReadFile(g.pointer); err != nil || !strings.Contains(string(data), "git.example/o/r") {
		t.Errorf("pointer: %q %v", data, err)
	}
	if len(g.opened) != 1 || g.opened[0] != "https://git.example/user/settings/applications" {
		t.Errorf("opened %v", g.opened)
	}
	if code := g.run(t, "auth", "status"); code != ExitOK || !strings.Contains(g.out.String(), "\trepo\t") {
		t.Errorf("status: %d %q", code, g.out.String())
	}
	if code := g.run(t, "auth", "logout"); code != ExitOK || g.out.String() != "ok\n" {
		t.Errorf("logout: %d %q", code, g.err.String())
	}
	if code := g.run(t, "auth", "status"); code != ExitFail || !strings.Contains(g.err.String(), "vcs auth setup") {
		t.Errorf("after logout: %d %q", code, g.err.String())
	}
}

func TestAuthSetupDeclineAndSkip(t *testing.T) {
	g := newAuthRig(t, "n\n\n\n", true, "env-token")
	g.vars["VCS_TOKEN"] = "env-token"
	if code := g.run(t, "auth", "setup"); code != ExitFail || len(g.opened) != 1 {
		t.Errorf("%d %v %q", code, g.opened, g.err.String())
	}
}

func TestAuthSetupNoTerminalNoToken(t *testing.T) {
	g := newAuthRig(t, "", false)
	g.vars["VCS_TOKEN"] = "bad-token"
	if code := g.run(t, "auth", "setup"); code != ExitFail || len(g.opened) != 0 || !strings.Contains(g.err.String(), "/user/settings/applications") {
		t.Errorf("%d %v %q", code, g.opened, g.err.String())
	}
	if code := g.run(t, "auth", "status"); code != ExitFail || !strings.Contains(g.out.String(), "refused") {
		t.Errorf("status: %d %q", code, g.out.String())
	}
}

func TestAuthVerbErrors(t *testing.T) {
	g := newAuthRig(t, "", false)
	for _, args := range [][]string{{"auth", "status", "extra"}, {"auth", "status", "--yes"}} {
		if code := g.run(t, args...); code != ExitUsage {
			t.Errorf("%v: %d", args, code)
		}
	}
	g.env.Auth.Kind = func(string) (forge.Kind, error) { return forge.KindGitHubEnterprise, nil }
	if code := g.run(t, "auth", "setup"); code != ExitUnavailable {
		t.Errorf("no driver: %d", code)
	}
	g.env.RemoteURL = func() (string, error) { return "", io.EOF }
	g.env.Exec = nil
	if code := g.run(t, "auth", "status"); code != ExitFail {
		t.Errorf("no remote: %d", code)
	}
	g.env.Auth = nil
	if code := g.run(t, "auth", "status"); code != ExitUnavailable {
		t.Errorf("no auth: %d", code)
	}
}

func TestFailedCallNamesAuthSetup(t *testing.T) {
	g := newAuthRig(t, "", false)
	g.env.NewClient = func(string, string) (forge.Client, error) {
		return fake{err: &forge.Error{Status: 401, Path: "repos/o/r/pulls/1"}}, nil
	}
	if code := g.run(t, "pr", "status", "1"); code != ExitFail || !strings.Contains(g.err.String(), "vcs auth setup") {
		t.Errorf("%d %q", code, g.err.String())
	}
}

// VCS_TOKEN names no host, so it goes to the home remote only.
func TestAuthEnvTokenStaysHome(t *testing.T) {
	g := newAuthRig(t, "", false, "env-token")
	g.vars["VCS_TOKEN"] = "env-token"
	g.env.Exec = func(_ context.Context, _ string, _ []string, stdout, _ io.Writer) int {
		_, _ = io.WriteString(stdout, "upstream\thttps://other.example/o/r.git (fetch)\n")
		return 0
	}
	if code := g.run(t, "auth", "setup", "--yes"); code != ExitFail {
		t.Fatalf("%d %q", code, g.err.String())
	}
	want := "git.example\tenv\tready as maria\nother.example\tnone\tno token\n"
	if g.out.String() != want {
		t.Errorf("out %q", g.out.String())
	}
}

func TestAuthSetupHostWideAndNoGit(t *testing.T) {
	// --new skips the found token. --host-wide keeps the pasted one for the host.
	g := newAuthRig(t, "n\n\nn\n", true, "env-token", "pasted-token")
	g.vars["VCS_TOKEN"] = "env-token"
	g.pasted = []string{"pasted-token"}
	if code := g.run(t, "auth", "setup", "--new", "--host-wide"); code != ExitOK || g.out.String() != "git.example\tstore\tready as maria\n" {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	if !strings.Contains(g.err.String(), "VCS_TOKEN is set") {
		t.Errorf("no warning: %q", g.err.String())
	}
	if _, err := os.Stat(g.pointer); !os.IsNotExist(err) {
		t.Error("a host-wide token wrote the pointer")
	}
	// Outside a checkout there is no place for the pointer, so no repository key stays.
	g = newAuthRig(t, "", true, "pasted-token")
	g.noGit = true
	g.pasted = []string{"pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitFail || !strings.Contains(g.err.String(), "--host-wide") {
		t.Errorf("no git: %d %q", code, g.err.String())
	}
	if code := g.run(t, "auth", "logout"); code != ExitOK {
		t.Errorf("logout with no git: %d %q", code, g.err.String())
	}
}

// A logout removes tokens only, so it names a session file that is still readable.
func TestAuthLogoutNamesAnOldSessionFile(t *testing.T) {
	g := newAuthRig(t, "", false)
	g.env.ConfigDir = t.TempDir()
	path := filepath.Join(g.env.ConfigDir, "session.git.example.json")
	if err := os.WriteFile(path, []byte(`{"host":"git.example","i_like_gitea":"c"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := g.run(t, "auth", "logout"); code != ExitOK || !strings.Contains(g.err.String(), path) {
		t.Errorf("%d %q", code, g.err.String())
	}
}

func TestAuthSetupOffersTheOwner(t *testing.T) {
	// The answers: open, done, the owner choice, and no web session.
	g := newAuthRig(t, "\n\n3\nn\n", true, "pasted-wide")
	g.pasted = []string{"pasted-wide"}
	if code := g.run(t, "auth", "setup"); code != ExitOK || !strings.HasPrefix(g.out.String(), "git.example\towner\t") {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	if !strings.Contains(g.err.String(), "Use it for every repository of o\n") {
		t.Errorf("no offer: %q", g.err.String())
	}
	if _, err := os.Stat(g.pointer); !os.IsNotExist(err) {
		t.Error("an owner key wrote the pointer")
	}
	if code := g.run(t, "auth", "status"); code != ExitOK || !strings.Contains(g.out.String(), "\towner\t") {
		t.Errorf("status: %d %q", code, g.out.String())
	}
	if code := g.run(t, "auth", "logout"); code != ExitOK {
		t.Fatalf("logout: %d %q", code, g.err.String())
	}
	if code := g.run(t, "auth", "status"); code != ExitFail {
		t.Errorf("after logout: %d %q", code, g.out.String())
	}
}

func TestAuthSetupKeepsAWideTokenForTheRepository(t *testing.T) {
	// The person keeps it, after a number that is not a choice.
	g := newAuthRig(t, "\n\n9\n2\nn\n", true, "pasted-wide")
	g.pasted = []string{"pasted-wide"}
	if code := g.run(t, "auth", "setup"); code != ExitOK || !strings.HasPrefix(g.out.String(), "git.example\trepo\t") {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	if !strings.Contains(g.err.String(), "Too wide:") {
		t.Errorf("the summary hides the reach: %q", g.err.String())
	}
}

// On Forgejo, the narrow choice asks for another token.
func TestAuthSetupPastesANarrowToken(t *testing.T) {
	g := newAuthRig(t, "\n\n\nn\n", true, "pasted-wide", "pasted-token")
	g.pasted = []string{"pasted-wide", "pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitOK || g.out.String() != "git.example\trepo\tready as maria\n" {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
}

// GitHub keeps the same token after an edit, so setup tests it again and asks for no paste.
func TestAuthSetupNarrowsAGitHubToken(t *testing.T) {
	// The answers: Enter to open, Enter after the choices, the narrow choice, and Enter after
	// the edit.
	g := newAuthRig(t, "\n\n\n\n", true)
	reads := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/repos" {
			if reads++; reads == 1 {
				_, _ = w.Write([]byte(`[{"full_name":"o/two","private":true}]`))
				return
			}
			_, _ = w.Write([]byte(`[]`))
			return
		}
		_, _ = w.Write([]byte(`{"login":"maria"}`))
	}))
	t.Cleanup(s.Close)
	g.env.Auth.Kind = func(string) (forge.Kind, error) { return forge.KindGitHub, nil }
	g.env.Auth.APIBase = func(forge.Kind, string) string { return s.URL }
	g.env.Auth.HTTP = s.Client()
	g.pasted = []string{"pasted-token"}
	if code := g.run(t, "auth", "setup"); code != ExitOK || g.out.String() != "git.example\trepo\tready as maria\n" {
		t.Fatalf("%d %q %q", code, g.out.String(), g.err.String())
	}
	for _, want := range []string{"Step 1 of 3", "Step 3 of 3", "Limit the token", "Done. vcs has a token"} {
		if !strings.Contains(g.err.String(), want) {
			t.Errorf("no %q in %q", want, g.err.String())
		}
	}
	if strings.Contains(g.err.String(), "Too wide") || len(g.opened) != 1 {
		t.Errorf("after the edit: %v %q", g.opened, g.err.String())
	}
	t.Log(g.err.String())
}
