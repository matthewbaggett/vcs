package session

import (
	"os"
	"path/filepath"
	"strings"
)

// jarPath is where vcs-session.sh kept the cookie jar of a host. FORGEJO_SESSION_JAR overrides it.
func jarPath(host string) string {
	if p := os.Getenv("FORGEJO_SESSION_JAR"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "forgejo", "session."+host+".jar")
}

// loadJar reads the session cookie from a Netscape cookie jar. A line holds seven tab-separated
// fields: the domain, a flag, the path, secure, the expiry, the name, and the value. A line that
// starts with #HttpOnly_ is a cookie, and any other line that starts with # is a comment. The
// last cookie with a known name wins.
func loadJar(host string) (name, value string, ok bool) {
	p := jarPath(host)
	if p == "" {
		return "", "", false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", "", false
	}
	known := map[string]bool{}
	for _, n := range Candidates {
		known[n] = true
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(strings.TrimPrefix(line, "#HttpOnly_"), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 7 || !known[f[5]] || f[6] == "" {
			continue
		}
		name, value, ok = f[5], f[6], true
	}
	return name, value, ok
}
