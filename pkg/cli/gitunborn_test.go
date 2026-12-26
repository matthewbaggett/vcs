package cli

import (
	"path/filepath"
	"testing"
)

func TestGitBranchBeforeFirstCommit(t *testing.T) {
	r := newRig(t)
	d := filepath.Join(r.tmp, "new")
	r.git(r.tmp, "init", "-q", "-b", "main", d)
	r.write(filepath.Join(d, "file.txt"), "one\n", 0o644)
	r.git(d, "add", "file.txt")

	r.run(d, "branch", "create", "feature/first")
	if r.rc != ExitOK {
		t.Fatalf("create: %d %s", r.rc, r.out)
	}
	if got := r.git(d, "symbolic-ref", "--short", "HEAD"); got != "feature/first" {
		t.Errorf("branch: %q", got)
	}
	r.run(d, "commit", "-m", "Start the repository")
	if r.rc != ExitOK {
		t.Fatalf("commit: %d %s", r.rc, r.out)
	}
	if got := r.git(d, "show", "--name-only", "--format=%s", "HEAD"); got != "Start the repository\n\nfile.txt" {
		t.Errorf("first commit: %q", got)
	}
}
