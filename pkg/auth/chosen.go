package auth

import (
	"context"
	"net"
	"net/url"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// Chosen reports whether the user chose this server. VCS_TOKEN, FORGEJO_TOKEN_FILE, a netrc
// login, and VCS_PASSWORD name no server. They go to a chosen one only, because the remote of a
// checkout can name any server.
//
// These choose a server. A login of tea or fj. A key that vcs stored. A netrc machine line.
// VCS_HOST. A CI job that runs on it.
func (s *System) Chosen(ctx context.Context, host, repo string) bool {
	if !hostRe.MatchString(host) {
		return false
	}
	want := serverName(host)
	for _, k := range []string{"VCS_HOST", "GITHUB_SERVER_URL", "FORGEJO_SERVER_URL"} {
		for _, v := range strings.Split(s.Getenv(k), ",") {
			if serverName(v) == want {
				return true
			}
		}
	}
	if forge.NetrcMachine(s.netrcPath(), want) || forge.TeaToken(host) != "" {
		return true
	}
	if tok, _ := s.fromFJ(host); tok != "" {
		return true
	}
	if _, ok := s.repoKey(ctx, host, repo); ok {
		return true
	}
	if _, ok := s.ownerKey(ctx, host, repo); ok {
		return true
	}
	r, err := s.Records()
	if err != nil || r[host] == "" {
		return false
	}
	tok, _ := s.fromStore(ctx, host)
	return tok != ""
}

// Withheld says why the token of the environment does not go to a server. It is empty when
// there is no such token, or when the user chose the server.
func (s *System) Withheld(ctx context.Context, kind forge.Kind, host, repo string) string {
	if isGitHub(kind) {
		return ""
	}
	_, name := s.envToken()
	if name == "" || s.Chosen(ctx, host, repo) {
		return ""
	}
	return name + " is set, but vcs does not send it to " + host + ", a server that you did not choose. To allow it, set VCS_HOST=" + host
}

// serverName is the host of a value, such as a URL or host:port, in lower case with no port.
func serverName(v string) string {
	v = strings.TrimSpace(v)
	if strings.Contains(v, "://") {
		if u, err := url.Parse(v); err == nil {
			v = u.Host
		}
	}
	if h, _, err := net.SplitHostPort(v); err == nil {
		v = h
	}
	return strings.ToLower(v)
}

func (s *System) netrcPath() string {
	if p := s.Getenv("NETRC"); p != "" {
		return p
	}
	if s.Home == "" {
		return ""
	}
	return s.Home + "/.netrc"
}
