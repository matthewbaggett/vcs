package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

// Cookie is one cookie of a server.
type Cookie struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// RememberNames are the names of the cookie that keeps a login. Forgejo names it persistent and
// Gitea names it gitea_incredible. The server setting COOKIE_REMEMBER_NAME can change it.
var RememberNames = []string{"persistent", "gitea_incredible"}

// IsRemember tells whether a cookie of this name keeps a login.
func IsRemember(name string) bool { return contains(RememberNames, name) }

// SignInAgain uses the remember cookie to get a new session. It returns the session, and the
// remember cookie to keep from now on. Gitea changes that cookie on each use.
func SignInAgain(ctx context.Context, baseURL string, remember Cookie) (Cookie, Cookie, error) {
	baseURL = strings.TrimRight(baseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/user/login", nil)
	if err != nil {
		return Cookie{}, remember, err
	}
	req.AddCookie(&http.Cookie{Name: remember.Name, Value: remember.Value})
	resp, err := client().Do(req)
	if err != nil {
		return Cookie{}, remember, err
	}
	_ = resp.Body.Close()
	next := remember
	var set []*http.Cookie
	for _, ck := range resp.Cookies() {
		switch {
		case ck.MaxAge < 0 || ck.Value == "":
		case ck.Name == remember.Name:
			next.Value = ck.Value
		case !notSession[ck.Name]:
			set = append(set, ck)
		}
	}
	// A refused remember cookie can still come with a session that has no user, so test it.
	name, value, err := working(ctx, baseURL, set)
	if err != nil {
		return Cookie{}, next, fmt.Errorf("%w: the server did not accept the remember cookie %s (HTTP %d)", ErrNoSession, remember.Name, resp.StatusCode)
	}
	return Cookie{name, value}, next, nil
}

// working returns the first of the cookies that the server accepts as a session. It tries the
// known names first.
func working(ctx context.Context, baseURL string, set []*http.Cookie) (string, string, error) {
	for _, want := range append(append([]string{}, Candidates...), "") {
		for _, ck := range set {
			if (want == "" && contains(Candidates, ck.Name)) || (want != "" && ck.Name != want) {
				continue
			}
			if err := Check(ctx, baseURL, ck.Name, ck.Value); err == nil {
				return ck.Name, ck.Value, nil
			}
		}
	}
	return "", "", ErrNoSession
}

// KeepEvery is how long vcs leaves a session before it makes sure of it again.
const KeepEvery = 12 * time.Hour

// rotating names the remember cookie that the server replaces on each use, with a new end date.
const rotating = "gitea_incredible"

// KeepAlive keeps a stored session from an end through no use. Once in each KeepEvery it shows
// the session to the server, and it renews a refused one. On Gitea it also uses the remember
// cookie, which moves the end date of that cookie on. It does nothing for a host with no stored
// session, and it reports nothing, because the call that needs the session does that.
func KeepAlive(ctx context.Context, v *vault.Vault, baseURL, host string) {
	data, ok, _ := v.Get(vault.SessionEntry(host))
	var f file
	if !ok || json.Unmarshal([]byte(data), &f) != nil || time.Since(f.Kept) < KeepEvery {
		return
	}
	// A write moves an old session file into the vault, and an earlier vcs reads only that file.
	// Only a sign-in or a sign-out may move it.
	if f.Value == "" || v.OldFile(vault.SessionEntry(host)) != "" {
		return
	}
	// The time goes in first, so that a second vcs does not do the same work, and a server with
	// no answer does not slow each call. The time of the sign-in stays.
	f.Kept = time.Now().UTC().Truncate(time.Second)
	touched, _ := json.Marshal(f)
	if v.Put(vault.SessionEntry(host), string(touched), true) != nil {
		return
	}
	if f.Remember != nil && f.Remember.Name == rotating {
		if s, next, err := SignInAgain(ctx, baseURL, *f.Remember); err == nil {
			_ = Save(v, host, s.Name, s.Value, next)
			return
		}
	}
	_, _, _ = Renew(ctx, v, baseURL, host)
}

// Renew returns a session that the server accepts. It keeps the stored session when that one is
// good. Else it signs in again with the stored remember cookie, and it stores the result.
func Renew(ctx context.Context, v *vault.Vault, baseURL, host string) (string, string, error) {
	name, value, err := Load(v, host)
	if err != nil {
		return "", "", err
	}
	err = Check(ctx, baseURL, name, value)
	if !errors.Is(err, ErrNoSession) {
		return name, value, err
	}
	remember, ok := Remembered(v, host)
	if !ok {
		return name, value, err
	}
	s, next, err := SignInAgain(ctx, baseURL, remember)
	if err != nil {
		return name, value, err
	}
	if err := Save(v, host, s.Name, s.Value, next); err != nil {
		return "", "", err
	}
	return s.Name, s.Value, nil
}
