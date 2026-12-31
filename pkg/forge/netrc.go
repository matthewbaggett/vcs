package forge

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// netrcWarn gets the warning about a netrc file that other users can read.
var netrcWarn io.Writer = os.Stderr

// NetrcLogin returns the login and password that ~/.netrc holds for a host.
// It returns empty strings when the file or the host is missing.
func NetrcLogin(host string) (login, password string) {
	path := os.Getenv("NETRC")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", ""
		}
		path = filepath.Join(home, ".netrc")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	login, password = parseNetrc(string(data), host)
	// Windows has no file mode of this kind.
	if st, err := os.Stat(path); err == nil && password != "" && runtime.GOOS != "windows" && st.Mode().Perm()&0o044 != 0 {
		_, _ = fmt.Fprintf(netrcWarn, "vcs: warning: other users can read %s, which holds a password. Run: chmod 600 %s\n", path, path)
	}
	return login, password
}

// NetrcMachine reports whether the netrc file at path has a machine line for the host. The
// default entry names no server, so it does not count.
func NetrcMachine(path, host string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	toks := strings.Fields(string(data))
	for i := 0; i+1 < len(toks); i++ {
		if toks[i] == "machine" && strings.EqualFold(toks[i+1], host) {
			return true
		}
	}
	return false
}

func parseNetrc(data, host string) (login, password string) {
	toks := strings.Fields(data)
	in := false
	for i := 0; i < len(toks); i++ {
		switch toks[i] {
		case "machine":
			if i+1 < len(toks) {
				i++
				in = toks[i] == host
			}
		case "default":
			in = true
		case "login":
			if i+1 < len(toks) {
				i++
				if in && login == "" {
					login = toks[i]
				}
			}
		case "password":
			if i+1 < len(toks) {
				i++
				if in && password == "" {
					password = toks[i]
				}
			}
		}
	}
	return login, password
}
