package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/session"
)

// loginSite is the web side of a forge. It accepts the cookie value good. With secondFactor
// set, a password login goes on to the two-factor page.
func loginSite(t *testing.T, secondFactor bool) (*httptest.Server, *[]string) {
	t.Helper()
	users := &[]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/login":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			*users = append(*users, r.PostForm.Get("user_name"))
			next := "/"
			if secondFactor {
				next = "/user/two_factor"
			} else {
				http.SetCookie(w, &http.Cookie{Name: "session", Value: "good"})
			}
			w.Header().Set("Location", next)
			w.WriteHeader(http.StatusSeeOther)
		case "/user/settings":
			if c, err := r.Cookie("session"); err == nil && c.Value == "good" {
				return
			}
			w.WriteHeader(http.StatusSeeOther)
		}
	}))
	t.Cleanup(s.Close)
	return s, users
}

func sessionRig(t *testing.T, stdin string, secondFactor bool) (*authRig, *[]string) {
	t.Helper()
	g := newAuthRig(t, stdin, true, "env-token")
	s, users := loginSite(t, secondFactor)
	g.env.BaseURL = func(string) string { return s.URL }
	// The session and the token share one vault, as in the binary.
	g.env.Vault = g.env.Auth.System.Vault()
	return g, users
}

func TestSessionLoginAsksNothingWithAGoodSession(t *testing.T) {
	g, users := sessionRig(t, "maria\n", false)
	g.pasted = []string{"typed-password"}
	if code := g.run(t, "session", "login"); code != ExitOK || !strings.Contains(g.err.String(), "Signed in to git.example as maria.") {
		t.Fatalf("first login: %d %q", code, g.err.String())
	}
	if code := g.run(t, "session", "login"); code != ExitOK || g.out.String() != "ok\n" ||
		!strings.Contains(g.err.String(), "Already signed in to git.example.") {
		t.Errorf("second login: %d %q", code, g.err.String())
	}
	if len(*users) != 1 {
		t.Errorf("logins sent: %v", *users)
	}
}

// A login with a good session still moves the session file of an earlier vcs into the vault.
func TestSessionLoginMovesAnOldSessionFile(t *testing.T) {
	g, users := sessionRig(t, "", false)
	v := g.env.Vault
	path := filepath.Join(v.Dir, "session.git.example.json")
	if err := os.MkdirAll(v.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"host":"git.example","name":"session","i_like_gitea":"good"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := g.run(t, "session", "login"); code != ExitOK || !strings.Contains(g.err.String(), "Moved "+path) {
		t.Fatalf("login: %d %q", code, g.err.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the old file is still there")
	}
	if _, val, err := session.Load(v, "git.example"); err != nil || val != "good" || len(*users) != 0 {
		t.Errorf("%q %v, logins %v", val, err, *users)
	}
}

func TestSessionLoginOffersTheUserOfTheStoredToken(t *testing.T) {
	g, users := sessionRig(t, "\n", false)
	// Keep the token of the host and record its source, as auth setup does.
	sys := g.env.Auth.System
	if err := sys.SaveKeyring(t.Context(), "git.example", auth.Secret("env-token")); err != nil {
		t.Fatal(err)
	}
	if err := sys.Remember("git.example", auth.SourceStore); err != nil {
		t.Fatal(err)
	}
	g.pasted = []string{"typed-password"}
	if code := g.run(t, "session", "login"); code != ExitOK || !strings.Contains(g.err.String(), "User name [maria]: ") {
		t.Fatalf("login: %d %q", code, g.err.String())
	}
	if len(*users) != 1 || (*users)[0] != "maria" {
		t.Errorf("logins sent: %v", *users)
	}
}

func TestSessionLoginTakesACookieForASecondFactor(t *testing.T) {
	g, _ := sessionRig(t, "maria\n", true)
	g.pasted = []string{"typed-password", " good "}
	if code := g.run(t, "session", "login"); code != ExitOK || g.out.String() != "ok\n" ||
		!strings.Contains(g.err.String(), "needs a second factor") || strings.Contains(g.err.String(), "good") {
		t.Errorf("login: %d %q", code, g.err.String())
	}
	if code := g.run(t, "session", "status"); code != ExitOK {
		t.Errorf("status: %d", code)
	}
}

func TestSessionImportAsksAtAHiddenPrompt(t *testing.T) {
	g, _ := sessionRig(t, "", false)
	g.pasted = []string{"session=good"}
	if code := g.run(t, "session", "import"); code != ExitOK || !strings.Contains(g.err.String(), "Paste the cookie value: ") {
		t.Errorf("import: %d %q", code, g.err.String())
	}
	if code := g.run(t, "session", "import"); code != ExitUsage {
		t.Errorf("empty paste: %d", code)
	}
}

func TestSessionStatusSaysWhatIsWrong(t *testing.T) {
	g, _ := sessionRig(t, "", false)
	status := func(wantCode int, words ...string) {
		t.Helper()
		g.err.Reset()
		if code := g.run(t, "session", "status"); code != wantCode {
			t.Errorf("status: exit %d, %q", code, g.err.String())
		}
		for _, w := range words {
			if !strings.Contains(g.err.String(), w) {
				t.Errorf("status lacks %q: %q", w, g.err.String())
			}
		}
	}
	status(ExitNoSession, "none is saved in "+g.env.Vault.Path())

	if err := session.Save(g.env.Vault, "git.example", "session", "good"); err != nil {
		t.Fatal(err)
	}
	status(ExitOK, "The session was saved ")
	if err := session.Save(g.env.Vault, "git.example", "session", "stale"); err != nil {
		t.Fatal(err)
	}
	status(ExitNoSession, "HTTP 303", "The session was saved ")

	if err := g.env.Vault.Put("session/git.example", "junk", true); err != nil {
		t.Fatal(err)
	}
	status(ExitNoSession, "is damaged")
}

// An earlier vcs signs in to a file and cannot read the vault. A sign-in of this one deletes
// that file, so it says why the earlier one then has no session.
func TestSessionImportSaysThatItMovedAnOldFile(t *testing.T) {
	g, _ := sessionRig(t, "", false)
	old := filepath.Join(g.env.ConfigDir, "session.git.example.json")
	if err := os.MkdirAll(g.env.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(`{"host":"git.example","i_like_gitea":"good"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	g.pasted = []string{"session=good"}
	if code := g.run(t, "session", "import"); code != ExitOK || !strings.Contains(g.err.String(), "Moved "+old) {
		t.Errorf("import: %d %q", code, g.err.String())
	}
}

func TestSessionLoginStopsBeforeThePasswordOnALockedVault(t *testing.T) {
	g, users := sessionRig(t, "maria\n", false)
	dir := g.env.ConfigDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secrets.vault"), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.pasted = []string{"typed-password"}
	if code := g.run(t, "session", "login"); code != ExitFail || !strings.Contains(g.err.String(), "cannot open its vault") {
		t.Errorf("login: %d %q", code, g.err.String())
	}
	if len(g.pasted) != 1 || len(*users) != 0 {
		t.Errorf("vcs asked for the password: %v %v", g.pasted, *users)
	}
}

func TestSessionImportTakesABareRememberCookie(t *testing.T) {
	g, _ := sessionRig(t, "", false)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/login":
			if c, err := r.Cookie("persistent"); err == nil && c.Value == "kept" {
				http.SetCookie(w, &http.Cookie{Name: "session", Value: "good"})
				w.WriteHeader(http.StatusSeeOther)
			}
		case "/user/settings":
			if c, err := r.Cookie("session"); err != nil || c.Value != "good" {
				w.WriteHeader(http.StatusSeeOther)
			}
		}
	}))
	t.Cleanup(s.Close)
	g.env.BaseURL = func(string) string { return s.URL }
	g.pasted = []string{"kept"}
	if code := g.run(t, "session", "import"); code != ExitOK || g.out.String() != "ok\n" {
		t.Fatalf("import: %d %q", code, g.err.String())
	}
	g.pasted = []string{"other"}
	if code := g.run(t, "session", "import"); code != ExitFail {
		t.Errorf("unknown value: %d %q", code, g.err.String())
	}
}
