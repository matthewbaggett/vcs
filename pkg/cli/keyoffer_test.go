package cli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/keyfind"
)

// held is what a fake machine holds. read records each secret that vcs read.
type held struct {
	cookie, password string
	read             []string
}

func (h *held) Cookies(context.Context, string, []string) ([]keyfind.Cookie, error) {
	if h.cookie == "" {
		return nil, nil
	}
	return []keyfind.Cookie{{Browser: "Firefox", Name: "persistent", Value: func(context.Context) (string, error) {
		h.read = append(h.read, "cookie")
		return h.cookie, nil
	}}}, nil
}

func (h *held) Password(context.Context, string, string) (string, error) {
	h.read = append(h.read, "password")
	if h.password == "" {
		return "", errors.New("the keyring gave nothing")
	}
	return h.password, nil
}

// offerSite signs in with the remember cookie kept, or with the password pw.
func offerSite(t *testing.T) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/login":
			c, err := r.Cookie("persistent")
			remembered := err == nil && c.Value == "kept"
			if !remembered && (r.ParseForm() != nil || r.PostForm.Get("password") != "pw") {
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "good"})
			w.Header().Set("Location", "/")
			w.WriteHeader(http.StatusSeeOther)
		case "/user/settings":
			if c, err := r.Cookie("session"); err != nil || c.Value != "good" {
				w.WriteHeader(http.StatusSeeOther)
			}
		}
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func TestSessionLoginOffersWhatTheMachineHolds(t *testing.T) {
	url := offerSite(t)
	for _, tc := range []struct {
		name, answers    string
		cookie, password string
		read             string
		code             int
	}{
		{"cookie", "y\n", "kept", "pw", "cookie", ExitOK},
		{"cookie refused by the user, then password", "n\ny\n", "kept", "pw", "password", ExitOK},
		{"stale cookie, then password", "yes\ny\n", "old", "pw", "cookie password", ExitOK},
		{"no to all", "n\n\n", "kept", "pw", "", ExitFail},
		{"nothing in the keyring", "y\n", "", "", "password", ExitFail},
		{"wrong password", "y\n", "", "bad", "password", ExitFail},
	} {
		g := newAuthRig(t, tc.answers, true, "env-token")
		g.env.BaseURL = func(string) string { return url }
		g.env.Vault = g.env.Auth.System.Vault()
		g.env.KnownUser = func(string) string { return "maria" }
		m := &held{cookie: tc.cookie, password: tc.password}
		g.env.Keys = m
		code := g.run(t, "session", "login")
		if code != tc.code || strings.Join(m.read, " ") != tc.read {
			t.Errorf("%s: code %d, read %q, %q", tc.name, code, m.read, g.err.String())
		}
		if code == ExitOK && g.out.String() != "ok\n" {
			t.Errorf("%s: %q", tc.name, g.out.String())
		}
	}
}
