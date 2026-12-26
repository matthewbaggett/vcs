package session

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

// rememberForge is the web side of a forge. It accepts the session live, and it gives a new one
// for the remember cookie keep. With rotate set, it changes that cookie too, as Gitea does.
func rememberForge(t *testing.T, keep string, rotate bool) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/login":
			if r.Method == http.MethodPost {
				if err := r.ParseForm(); err != nil || r.PostForm.Get("remember") != "on" {
					t.Errorf("the login did not ask to be remembered: %v", err)
				}
				http.SetCookie(w, &http.Cookie{Name: "session", Value: "live"})
				http.SetCookie(w, &http.Cookie{Name: "persistent", Value: keep})
				w.Header().Set("Location", "/")
				w.WriteHeader(http.StatusSeeOther)
				return
			}
			c, err := r.Cookie("persistent")
			if err != nil || c.Value != keep {
				// A refused cookie goes away, and the page still starts a session with no user.
				http.SetCookie(w, &http.Cookie{Name: "persistent", MaxAge: -1})
				http.SetCookie(w, &http.Cookie{Name: "session", Value: "nobody"})
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "live"})
			if rotate {
				http.SetCookie(w, &http.Cookie{Name: "persistent", Value: "next"})
			}
			w.Header().Set("Location", "/")
			w.WriteHeader(http.StatusSeeOther)
		case "/user/settings":
			if c, err := r.Cookie("session"); err == nil && c.Value == "live" {
				return
			}
			w.WriteHeader(http.StatusSeeOther)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestLoginKeepsTheRememberCookie(t *testing.T) {
	s := rememberForge(t, "keep", false)
	name, value, remember, err := Login(context.Background(), s.URL, "me", "pw")
	if err != nil || name != "session" || value != "live" || remember != (Cookie{"persistent", "keep"}) {
		t.Fatalf("%q %q %v %v", name, value, remember, err)
	}
}

func TestRenewSignsInAgainWithTheRememberCookie(t *testing.T) {
	for _, tc := range []struct {
		rotate bool
		kept   string
	}{{false, "keep"}, {true, "next"}} {
		s := rememberForge(t, "keep", tc.rotate)
		v := testVault(t.TempDir())
		if err := Save(v, "h", "session", "dead", Cookie{"persistent", "keep"}); err != nil {
			t.Fatal(err)
		}
		name, value, err := Renew(context.Background(), v, s.URL, "h")
		if err != nil || name != "session" || value != "live" {
			t.Fatalf("renew: %q %q %v", name, value, err)
		}
		if _, stored, err := Load(v, "h"); err != nil || stored != "live" {
			t.Errorf("stored session: %q %v", stored, err)
		}
		if c, ok := Remembered(v, "h"); !ok || c.Value != tc.kept {
			t.Errorf("stored remember cookie: %v %v", c, ok)
		}
	}
}

func TestRenewKeepsAGoodSession(t *testing.T) {
	s := rememberForge(t, "other", false)
	v := testVault(t.TempDir())
	if err := Save(v, "h", "session", "live", Cookie{"persistent", "keep"}); err != nil {
		t.Fatal(err)
	}
	if _, value, err := Renew(context.Background(), v, s.URL, "h"); err != nil || value != "live" {
		t.Errorf("%q %v", value, err)
	}
}

func TestRenewFailsWithoutAUsableRememberCookie(t *testing.T) {
	s := rememberForge(t, "keep", false)
	for _, remember := range [][]Cookie{nil, {{"persistent", "stale"}}} {
		v := testVault(t.TempDir())
		if err := Save(v, "h", "session", "dead", remember...); err != nil {
			t.Fatal(err)
		}
		if _, value, err := Renew(context.Background(), v, s.URL, "h"); !errors.Is(err, ErrNoSession) || value != "dead" {
			t.Errorf("%v: %q %v", remember, value, err)
		}
	}
}

func TestKeepAliveWorksOnceInEachPeriod(t *testing.T) {
	calls := 0
	s := rememberForge(t, "keep", true)
	counted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		s.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(counted.Close)
	ctx := context.Background()
	for _, tc := range []struct {
		name, stored, remember, kept string
	}{
		{"a dead session", "dead", "persistent", "next"},
		{"a good Gitea session", "live", "gitea_incredible", "keep"},
	} {
		v := testVault(t.TempDir())
		old := `{"host":"h","name":"session","i_like_gitea":"` + tc.stored + `","remember":{"name":"` + tc.remember + `","value":"keep"}}`
		if err := v.Put(vault.SessionEntry("h"), old, true); err != nil {
			t.Fatal(err)
		}
		KeepAlive(ctx, v, counted.URL, "h")
		if _, value, err := Load(v, "h"); err != nil || (tc.remember == "persistent" && value != "live") {
			t.Errorf("%s: %q %v", tc.name, value, err)
		}
		if c, _ := Remembered(v, "h"); c.Value != tc.kept {
			t.Errorf("%s: remember cookie %q", tc.name, c.Value)
		}
		before := calls
		KeepAlive(ctx, v, counted.URL, "h")
		if calls != before {
			t.Errorf("%s: a second call asked the server", tc.name)
		}
	}
	KeepAlive(ctx, testVault(t.TempDir()), counted.URL, "h")
}
