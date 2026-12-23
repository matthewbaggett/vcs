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
	// Wider says how far the token reaches beyond the repository. It is empty when the read
	// calls show nothing, which proves nothing about public repositories or write access.
	Wider string
	// OwnerWide is true when the token reaches other repositories of the same owner, so it can
	// serve them all.
	OwnerWide bool
}

// Good reports whether a verb can use the token.
func (r Report) Good() bool { return !r.Rejected && !r.NoRepo }

// Scopes are the scopes that the verbs need. With repoOnly, they are the ones that a token for
// one repository can hold. On Forgejo, those are the repository and issue scopes only.
func Scopes(kind forge.Kind, repoOnly bool) []string {
	switch {
	case isGitHub(kind) && repoOnly:
		return []string{"contents: write", "pull requests: write", "issues: write", "actions: write", "workflows: write"}
	case isGitHub(kind):
		return []string{"repo", "workflow"}
	case repoOnly:
		return []string{"write:repository", "write:issue"}
	}
	return []string{"read:user", "write:repository", "write:issue", "write:package"}
}

// Untested says what a read call cannot prove. It is empty for a GitHub token that names its
// scopes.
func Untested(kind forge.Kind, repoOnly bool) string {
	if isGitHub(kind) && !repoOnly {
		return ""
	}
	return "write access is not tested. The verbs need " + strings.Join(Scopes(kind, repoOnly), ", ")
}

// TokenPage is the address of the page that makes a token. With a repo, it makes the smallest
// token that the forge can make. The address never holds a token.
func TokenPage(kind forge.Kind, host, repo string) string {
	base := "https://" + host
	switch {
	case !isGitHub(kind):
		return base + "/user/settings/applications"
	case repo == "":
		scopes := strings.Join(Scopes(kind, false), ",")
		return base + "/settings/tokens/new?description=vcs&scopes=" + scopes
	}
	// A classic token always reaches more than one repository. A fine-grained token can stop at one.
	owner, name, _ := strings.Cut(repo, "/")
	title := "vcs " + name
	if len(title) > 40 {
		title = title[:40]
	}
	q := url.Values{"name": {title}, "description": {"vcs for " + repo}, "target_name": {owner}, "expires_in": {"90"}}
	for _, p := range []string{"contents", "pull_requests", "issues", "actions", "workflows"} {
		q.Set(p, "write")
	}
	query := q.Encode()
	return base + "/settings/personal-access-tokens/new?" + query
}

// PickRepo says what the person must choose on the page, because no address can choose it.
func PickRepo(kind forge.Kind, repo string) string {
	if isGitHub(kind) {
		return "Under \"Repository access\", click \"Only select repositories\", and tick " + repo + " only."
	}
	return "Select 'Specific repositories', and pick " + repo + ". Forgejo has this choice from version 15."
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
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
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
		for _, s := range Scopes(kind, false) {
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
	switch {
	case repo == "" || r.NoRepo:
	case classic:
		r.Wider, r.OwnerWide = "a classic token reaches every repository of the account", true
	default:
		r.Wider, r.OwnerWide = wider(get, kind, repo)
	}
	return r, nil
}

// wider lists the private repositories that the token can read, and reports any beyond repo.
// Each token reads public repositories, so they show nothing. A refused or unknown answer
// gives an empty result. The second result is true when one of them has the owner of repo.
func wider(get func(string) (reply, error), kind forge.Kind, repo string) (string, bool) {
	path := "/repos/search?is_private=true&limit=50"
	if isGitHub(kind) {
		path = "/user/repos?visibility=private&per_page=100"
	}
	res, err := get(path)
	if err != nil || res.status != http.StatusOK {
		return "", false
	}
	type item struct {
		Name    string `json:"full_name"`
		Private bool   `json:"private"`
	}
	var list []item
	if isGitHub(kind) {
		_ = json.Unmarshal(res.body, &list)
	} else {
		var out struct {
			Data []item `json:"data"`
		}
		_ = json.Unmarshal(res.body, &out)
		list = out.Data
	}
	owner, _, _ := strings.Cut(repo, "/")
	same, other := 0, 0
	for _, i := range list {
		switch o, _, _ := strings.Cut(i.Name, "/"); {
		case !i.Private || strings.EqualFold(i.Name, repo):
		case strings.EqualFold(o, owner):
			same++
		default:
			other++
		}
	}
	// The call reads one page. A full page means that there can be more.
	atLeast := ""
	if (isGitHub(kind) && len(list) >= 100) || (!isGitHub(kind) && len(list) >= 50) {
		atLeast = "at least "
	}
	switch {
	case other > 0:
		return fmt.Sprintf("it reaches %s%d more private repositories, %d of them outside %s", atLeast, same+other, other, owner), same > 0
	case same > 0:
		noun := "repositories"
		if same == 1 {
			noun = "repository"
		}
		return fmt.Sprintf("it reaches %s%d more private %s of %s", atLeast, same, noun, owner), true
	}
	return "", false
}

// ForRepo drops the areas that a token for one repository cannot hold, so they do not show as
// missing. On Forgejo, such a token holds the repository and issue scopes only.
func (r Report) ForRepo(kind forge.Kind) Report {
	if isGitHub(kind) {
		return r
	}
	var keep []string
	for _, m := range r.Missing {
		if m != "read:user" && m != "read:package" {
			keep = append(keep, m)
		}
	}
	r.Missing = keep
	return r
}
