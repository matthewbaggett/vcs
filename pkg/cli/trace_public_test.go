package cli

import (
	"strings"
	"testing"
	"time"
)

// A body on github.com names no machine and no session. A body on another forge keeps both.
func TestTraceNamesNoMachineOnGitHub(t *testing.T) {
	for url, public := range map[string]bool{
		"https://github.com/o/r.git":           true,
		"git@GitHub.com:o/r.git":               true,
		"ssh://git@ssh.github.com:443/o/r.git": true,
		"https://git.example/o/r.git":          false,
		"https://github.com.evil.example/o/r":  false,
		"ssh://git@git.grey.ooo:222/o/r.git":   false,
	} {
		env := Env{
			Getenv:    func(string) string { return "session-1" },
			Hostname:  func() string { return "box" },
			Now:       func() time.Time { return time.Unix(0, 0) },
			RemoteURL: func() (string, error) { return url, nil },
		}
		got := stampTrace(env, map[string]string{"trace": "x"}, "Text.")
		named := strings.Contains(got, "session=session-1") && strings.Contains(got, "host=box")
		hidden := strings.Contains(got, "session=? host=?")
		if named == public || hidden != public {
			t.Errorf("%s: %q", url, got)
		}
		// --host wins over the remote.
		if got := stampTrace(env, map[string]string{"host": "github.com"}, "Text."); strings.Contains(got, "box") {
			t.Errorf("--host github.com: %q", got)
		}
	}
}
