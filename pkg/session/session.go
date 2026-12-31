// Package session keeps a web session for a forge host. Some routes, such as rerun,
// take a session cookie and refuse a token.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

// CookieName is the legacy name of the session cookie. Gitea uses it, and so did older
// Forgejo. A session saved with no name has this one.
const CookieName = "i_like_gitea"

// Candidates are the names of the session cookie that vcs tries first. git.grey.ooo names it session. Forgejo has used
// i_like_forgejo since release 1.20. The server setting [session] COOKIE_NAME can change it.
var Candidates = []string{"session", "i_like_forgejo", CookieName}

// ErrNoSession means the host has no session, or the server no longer accepts it.
var ErrNoSession = errors.New("no session")

// ErrSecondFactor means that the account needs a second factor, which a password login cannot
// give. The cookie of a browser does.
var ErrSecondFactor = errors.New("this account needs a second factor")

type file struct {
	Host string `json:"host"`
	// Name is the cookie name. Older files have none, and then it is CookieName.
	Name  string `json:"name,omitempty"`
	Value string `json:"i_like_gitea"`
	// Remember is the cookie that can get a new session with no password.
	Remember *Cookie `json:"remember,omitempty"`
	// Kept is when vcs last made sure of the session.
	Kept time.Time `json:"kept,omitzero"`
	// Saved is when a sign-in wrote the session. Older files and vaults have none.
	Saved time.Time `json:"saved,omitzero"`
}

// SavedAt says when a sign-in stored the session of a host. It is the zero time when vcs does
// not know.
func SavedAt(v *vault.Vault, host string) time.Time {
	data, _, _ := v.Get(vault.SessionEntry(host))
	var f file
	_ = json.Unmarshal([]byte(data), &f)
	return f.Saved
}

// Save keeps the cookie name and value of a host in the vault, with the remember cookie when
// there is one.
func Save(v *vault.Vault, host, name, value string, remember ...Cookie) error {
	now := time.Now().UTC().Truncate(time.Second)
	f := file{Host: host, Name: name, Value: value, Kept: now, Saved: now}
	if len(remember) > 0 && remember[0].Value != "" {
		f.Remember = &remember[0]
	}
	data, _ := json.Marshal(f)
	return v.Put(vault.SessionEntry(host), string(data), true)
}

// Remembered returns the remember cookie of a host, when the vault holds one.
func Remembered(v *vault.Vault, host string) (Cookie, bool) {
	data, ok, _ := v.Get(vault.SessionEntry(host))
	var f file
	if !ok || json.Unmarshal([]byte(data), &f) != nil || f.Remember == nil {
		return Cookie{}, false
	}
	return *f.Remember, true
}

// Load reads the cookie name and value of a host. It returns ErrNoSession when there is none.
func Load(v *vault.Vault, host string) (name, value string, err error) {
	data, ok, err := v.Get(vault.SessionEntry(host))
	if !ok {
		if err != nil {
			return "", "", fmt.Errorf("%w: %w", ErrNoSession, err)
		}
		// A jar that vcs-session.sh saved still works. It is a Netscape cookie file.
		if n, v, ok := loadJar(host); ok {
			return n, v, nil
		}
		return "", "", fmt.Errorf("%w: none is saved in %s", ErrNoSession, v.Path())
	}
	var f file
	if json.Unmarshal([]byte(data), &f) != nil || f.Value == "" {
		from := v.OldFile(vault.SessionEntry(host))
		if from == "" {
			from = v.Path()
		}
		return "", "", fmt.Errorf("%w: the saved session in %s is damaged", ErrNoSession, from)
	}
	if f.Name == "" {
		f.Name = CookieName
	}
	return f.Name, f.Value, nil
}

// Remove deletes the session of a host. A missing session is not an error.
func Remove(v *vault.Vault, host string) error {
	// Load reads the old jar when the vault has no entry, so the jar must lose it too.
	return errors.Join(v.Delete(vault.SessionEntry(host)), dropJar(host))
}

func client() *http.Client {
	return &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Check asks the server whether it accepts the cookie.
func Check(ctx context.Context, baseURL, name, value string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/user/settings", nil)
	if err != nil {
		return err
	}
	req.AddCookie(&http.Cookie{Name: name, Value: value})
	resp, err := client().Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: the server did not accept the cookie %s (HTTP %d)", ErrNoSession, name, resp.StatusCode)
	}
	return nil
}

// CheckAny tries a bare cookie value under each candidate name and returns the name that the
// server accepts.
func CheckAny(ctx context.Context, baseURL, value string) (string, error) {
	var last error
	for _, n := range Candidates {
		if last = Check(ctx, baseURL, n, value); last == nil {
			return n, nil
		}
	}
	return "", fmt.Errorf("%w: the server accepted the value under none of %s", ErrNoSession, strings.Join(Candidates, ", "))
}

// sameOrigin marks a request as a form post from the page of the host itself.
func sameOrigin(req *http.Request, baseURL string) {
	req.Header.Set("Origin", baseURL)
	req.Header.Set("Referer", baseURL+"/user/login")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
}

// notSession names cookies that never hold the login.
var notSession = map[string]bool{"persistent": true, "redirect_to": true, "lang": true, "_csrf": true, "_flash": true, "gitea_incredible": true, "macaron_flash": true}

// Login signs in with a user name and a password and returns the name and value of the
// session cookie. The name comes from the server. It asks the server to remember the login, and
// it returns that cookie too, empty when the server set none. An account with a second factor
// needs Import.
func Login(ctx context.Context, baseURL, user, password string) (string, string, Cookie, error) {
	var remember Cookie
	baseURL = strings.TrimRight(baseURL, "/")
	form := url.Values{"user_name": {user}, "password": {password}, "remember": {"on"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/user/login", strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", remember, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	sameOrigin(req, baseURL)
	resp, err := client().Do(req)
	if err != nil {
		return "", "", remember, err
	}
	_ = resp.Body.Close()
	loc := resp.Header.Get("Location")
	var set []*http.Cookie
	var names []string
	for _, ck := range resp.Cookies() {
		if ck.MaxAge < 0 || ck.Value == "" {
			continue
		}
		names = append(names, ck.Name)
		if IsRemember(ck.Name) {
			remember = Cookie{ck.Name, ck.Value}
		}
		if !notSession[ck.Name] {
			set = append(set, ck)
		}
	}
	// The report names the redirect and the cookie names. It never holds a value.
	report := fmt.Sprintf("HTTP %d, Location %q, cookies set: [%s]", resp.StatusCode, loc, strings.Join(names, " "))
	if resp.StatusCode != http.StatusSeeOther {
		return "", "", remember, fmt.Errorf("the login was refused (%s). Check the user name and password", report)
	}
	if strings.Contains(loc, "/user/two_factor") || strings.Contains(loc, "/user/webauthn") {
		return "", "", remember, fmt.Errorf("%w. Copy a cookie from a browser, then run: vcs session import", ErrSecondFactor)
	}
	if strings.HasSuffix(strings.SplitN(loc, "?", 2)[0], "/user/login") {
		return "", "", remember, fmt.Errorf("the login failed (%s). Check the user name and password", report)
	}
	// The server must accept the pair.
	name, value, err := working(ctx, baseURL, set)
	if err != nil {
		return "", "", remember, fmt.Errorf("the server set no session cookie that it accepts (%s)", report)
	}
	return name, value, remember, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
