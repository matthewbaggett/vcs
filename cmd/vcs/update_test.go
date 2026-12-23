package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/update"
)

func TestDailyNotice(t *testing.T) {
	// CI sets some of these, and each one turns the check off.
	for _, k := range []string{update.OffVariable, "CI", "GITHUB_ACTIONS", "FORGEJO_ACTIONS", "GITEA_ACTIONS", "GIT_DIR", "GIT_EXEC_PATH", "GIT_INDEX_FILE"} {
		t.Setenv(k, "")
	}
	dir := t.TempDir()
	kept := `{"latest":"v0.0.2"}`
	if err := os.WriteFile(filepath.Join(dir, "update.json"), []byte(kept), 0o600); err != nil {
		t.Fatal(err)
	}
	// The second process is a program that does nothing.
	u := &update.Updater{Version: "v0.0.1", Self: filepath.Join(dir, "no-such-program"), CacheDir: dir, ConfigDir: t.TempDir()}
	var out bytes.Buffer
	daily(u, []string{"update"}, true, &out)
	daily(u, []string{"version"}, false, &out)
	if out.Len() != 0 {
		t.Fatalf("a notice with the check off: %q", out.String())
	}
	daily(u, []string{"version"}, true, &out)
	if !strings.Contains(out.String(), "vcs v0.0.2 is out") {
		t.Errorf("notice: %q", out.String())
	}
}
