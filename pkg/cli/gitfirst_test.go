package cli

import (
	"path/filepath"
	"testing"
)

func TestFirstCommitAndPushOnTheDefaultBranch(t *testing.T) {
	for _, branch := range []string{"main", "master"} {
		r := newRig(t)
		origin := filepath.Join(r.tmp, "origin.git")
		d := filepath.Join(r.tmp, "new")
		r.git(r.tmp, "init", "-q", "--bare", "-b", branch, origin)
		r.git(r.tmp, "init", "-q", "-b", branch, d)
		r.git(d, "remote", "add", "origin", origin)
		r.write(filepath.Join(d, "file.txt"), "one\n", 0o644)
		r.git(d, "add", "file.txt")

		r.run(d, "commit", "-m", "Start the repository")
		if r.rc != ExitOK {
			t.Fatalf("%s: first commit: %d %s", branch, r.rc, r.out)
		}
		r.run(d, "push")
		if r.rc != ExitOK {
			t.Fatalf("%s: first push: %d %s", branch, r.rc, r.out)
		}
		if got := r.git(origin, "log", "--format=%s", branch); got != "Start the repository" {
			t.Errorf("%s: origin: %q", branch, got)
		}

		r.write(filepath.Join(d, "file.txt"), "two\n", 0o644)
		r.git(d, "add", "file.txt")
		r.run(d, "commit", "-m", "Change the file")
		if r.rc != ExitFail {
			t.Errorf("%s: second commit: %d %s", branch, r.rc, r.out)
		}
	}
}
