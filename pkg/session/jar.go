package session

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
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
		f, mine := cookieLine(line, host)
		if !mine || !known[f[5]] || f[6] == "" {
			continue
		}
		name, value, ok = f[5], f[6], true
	}
	return name, value, ok
}

// cookieLine splits one line of a jar. It reports whether the line is a cookie of the host.
// FORGEJO_SESSION_JAR names one file for every host, so the domain of the line says which server
// may get the cookie.
func cookieLine(line, host string) ([]string, bool) {
	line = strings.TrimSuffix(strings.TrimPrefix(line, "#HttpOnly_"), "\r")
	if line == "" || strings.HasPrefix(line, "#") {
		return nil, false
	}
	// A cookie jar names the domain with no port.
	bare, _, err := net.SplitHostPort(host)
	if err != nil {
		bare = host
	}
	f := strings.Split(line, "\t")
	if len(f) < 7 || !strings.EqualFold(strings.TrimPrefix(f[0], "."), bare) {
		return nil, false
	}
	return f, true
}

// dropJar takes each cookie of the host out of the old jar, so that a sign-out leaves no session
// to read. The cookies of other hosts stay. A missing jar is not an error.
func dropJar(host string) error {
	p := jarPath(host)
	if p == "" {
		return nil
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	kept := slices.DeleteFunc(slices.Clone(lines), func(line string) bool {
		_, mine := cookieLine(line, host)
		return mine
	})
	if len(kept) == len(lines) {
		return nil
	}
	return os.WriteFile(p, []byte(strings.Join(kept, "\n")), 0o600)
}
