package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitWithNoHKRunsTheCommonSet(t *testing.T) {
	r := newStagedRepo(t, false)
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "shellcheck"), "#!/bin/sh\necho a fault\nexit 1\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r.write("a.sh", "x\n")
	r.git("add", "a.sh")

	code, out := r.commit(nil)
	if code != ExitLint || !strings.Contains(out, "vcs: check pre-commit/shellcheck: failed") || !strings.Contains(out, "weaker") {
		t.Fatalf("no hook: code %d, out %s", code, out)
	}

	// A hook of the project takes the place of the set.
	writeFile(t, filepath.Join(r.dir, ".git", "hooks", "pre-commit"), "#!/bin/sh\nexit 0\n", 0o755)
	code, out = r.commit(nil)
	if code != ExitOK || strings.Contains(out, "shellcheck") {
		t.Fatalf("with a hook: code %d, out %s", code, out)
	}
}
