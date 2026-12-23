package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// Report is what the read calls say about one token.
type Report struct {
	// Rejected is true when the server refuses the token.
	Rejected bool
	// User is the login of the token, when the server tells it.
	User string
	// Missing names each scope or area that a read call shows as closed.
	Missing []string
	// NoRepo is true when the token cannot read the repository.
	NoRepo bool
}

// Good reports whether a verb can use the token.
func (r Report) Good() bool { return !r.Rejected && !r.NoRepo }

// Scopes are the scopes that the verbs need, by kind of forge.
func Scopes(kind forge.Kind) []string {
	if isGitHub(kind) {
		return []string{"repo", "workflow"}
	}
	return []string{"read:user", "write:repository", "write:issue", "write:package"}
}

// Untested says what a read call cannot prove. It is empty for GitHub, which names its scopes.
func Untested(kind forge.Kind) string {
	if isGitHub(kind) {
		return ""
	}
	return "write access is not tested. The verbs need write:repository, write:issue, and write:package"
}

// TokenPage is the address of the page that makes a token. It never holds a token.
func TokenPage(kind forge.Kind, host string) string {
	if isGitHub(kind) {
		return "https://" + host + "/settings/tokens/new?description=vcs&scopes=" + strings.Join(Scopes(kind), ",")
	}
	return "https://" + host + "/user/settings/applications"
}

// APIBase is the API root of a host.
func APIBase(kind forge.Kind, host string) string {
	if isGitHub(kind) {
		return "https://api.github.com"
	}
	return "https://" + host + "/api/v1"
}

type reply struct {
	status int
	header http.Header
	body   []byte
}

// Probe tests a token with read calls only. base is the API root, and repo is owner/name. An
// error means that the server did not answer, so it says nothing about the token.
func Probe(ctx context.Context, hc *http.Client, kind forge.Kind, base, repo string, tok Secret) (Report, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	get := func(path string) (reply, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+path, nil)
		if err != nil {
			return reply{}, err
		}
		scheme := "token "
		if isGitHub(kind) {
			scheme = "Bearer "
		}
		req.Header.Set("Authorization", scheme+tok.Reveal())
		resp, err := hc.Do(req)
		if err != nil {
			return reply{}, err
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			return reply{}, fmt.Errorf("the server answered HTTP %d", resp.StatusCode)
		}
		return reply{resp.StatusCode, resp.Header, body}, err
	}

	var r Report
	me, err := get("/user")
	if err != nil {
		return r, err
	}
	if me.status == http.StatusUnauthorized {
		r.Rejected = true
		return r, nil
	}
	if me.status == http.StatusOK {
		var u struct {
			Login string `json:"login"`
		}
		_ = json.Unmarshal(me.body, &u)
		r.User = u.Login
	}

	// A classic GitHub token names its scopes. A fine-grained one does not.
	classic := isGitHub(kind) && len(me.header.Values("X-OAuth-Scopes")) > 0
	if classic {
		have := map[string]bool{}
		for _, s := range strings.Split(me.header.Get("X-OAuth-Scopes"), ",") {
			have[strings.TrimSpace(s)] = true
		}
		for _, s := range Scopes(kind) {
			if !have[s] {
				r.Missing = append(r.Missing, s)
			}
		}
	}

	type area struct{ name, path string }
	var areas []area
	switch {
	case isGitHub(kind):
		areas = []area{
			{"repository", "/repos/" + repo},
			{"pull requests", "/repos/" + repo + "/pulls?per_page=1"},
			{"issues", "/repos/" + repo + "/issues?per_page=1"},
			{"actions", "/repos/" + repo + "/actions/runs?per_page=1"},
		}
		if classic {
			areas = areas[:1]
		}
	default:
		if me.status == http.StatusForbidden {
			r.Missing = append(r.Missing, "read:user")
		}
		owner, _, _ := strings.Cut(repo, "/")
		areas = []area{
			{"read:repository", "/repos/" + repo},
			{"read:issue", "/repos/" + repo + "/issues?limit=1"},
			{"read:package", "/packages/" + url.PathEscape(owner) + "?limit=1"},
		}
	}
	if repo == "" {
		areas = nil
	}
	for i, a := range areas {
		res, err := get(a.path)
		if err != nil {
			return r, err
		}
		switch res.status {
		case http.StatusUnauthorized:
			r.Rejected = true
			return r, nil
		case http.StatusForbidden:
			r.Missing = append(r.Missing, a.name)
			r.NoRepo = r.NoRepo || i == 0
		case http.StatusNotFound:
			// The first area is the repository itself. A later 404 is a feature that is off.
			r.NoRepo = r.NoRepo || i == 0
		}
	}
	return r, nil
}
