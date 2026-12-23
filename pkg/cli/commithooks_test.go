package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// commitSim is a project whose hk.pkl declares both commit stages. The fake hk logs each run.
type commitSim struct {
	git      *gitSim
	log      string
	bin      string // holds the fake hk. A file hk.push there declares pre-push
	hooksDir string
	tree     []string // the successive answers of write-tree. The last one repeats
	heads    []string // the successive answers for HEAD. The last one repeats
	verb     string
	skipped  string // HK_SKIP_HOOK as git saw it
}

func newCommitSim(t *testing.T, status string) *commitSim {
	t.Helper()
	s := &commitSim{git: &gitSim{branch: "feature/x", top: t.TempDir()}, log: filepath.Join(t.TempDir(), "log"), hooksDir: t.TempDir(), tree: []string{"one"}, heads: []string{"a", "b"}, verb: "commit"}
	writeFile(t, filepath.Join(s.git.top, "hk.pkl"), "hooks {}\n", 0o644)
	bin := t.TempDir()
	s.bin = bin
	writeFile(t, filepath.Join(bin, "hk"), `#!/bin/sh
case "$*" in
*--plan*) [ "$2" = pre-push ] && [ ! -f "$0.push" ] && { echo "commit must not ask about pre-push" >&2; exit 1; }; echo '{"steps":[{"name":"a"}]}'; exit 0 ;;
esac
echo "$2" >>"`+s.log+`"
[ "$2" = commit-msg ] && cat "$3" >>"`+s.log+`"
echo '{"status":"passed","steps":[{"name":"a","status":"`+status+`"}]}'
`, 0o755)
	t.Setenv("PATH", bin+":/bin:/usr/bin")
	return s
}

func (s *commitSim) run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out strings.Builder
	env := Env{Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }}
	env.Exec = func(ctx context.Context, name string, a []string, stdout, stderr io.Writer) int {
		switch line := strings.Join(a, " "); {
		case strings.HasSuffix(line, "write-tree"):
			_, _ = io.WriteString(stdout, s.tree[0]+"\n")
			if len(s.tree) > 1 {
				s.tree = s.tree[1:]
			}
			return 0
		case strings.HasSuffix(line, "rev-parse --verify --quiet HEAD"):
			_, _ = io.WriteString(stdout, s.heads[0]+"\n")
			if len(s.heads) > 1 {
				s.heads = s.heads[1:]
			}
			return 0
		case strings.HasSuffix(line, "log -1 --format=%B"):
			_, _ = io.WriteString(stdout, "Typed\n")
			return 0
		case strings.HasSuffix(line, "--git-path hooks"):
			_, _ = io.WriteString(stdout, s.hooksDir+"\n")
			return 0
		case strings.Contains(line, "config --get-regexp"):
			return 1
		}
		if slices.Contains(a, "commit") || slices.Contains(a, "push") {
			s.skipped = os.Getenv("HK_SKIP_HOOK")
		}
		return s.git.exec(ctx, name, a, stdout, stderr)
	}
	code := Run(context.Background(), append([]string{"git", s.verb}, args...), env)
	return code, out.String()
}

func (s *commitSim) runs(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(s.log)
	if err != nil {
		return nil
	}
	return strings.Fields(string(b))
}

func TestCommitRunsEachStageOnce(t *testing.T) {
	hk := "#!/bin/sh\nexec hk run pre-commit \"$@\"\n"
	both := []string{"pre-commit", "commit-msg", "Add"}
	for _, c := range []struct {
		name, hook string
		skips      bool
		args, ran  []string
	}{
		{"no hook", "", true, []string{"-m", "Add"}, both},
		{"hk hook", hk, true, []string{"-m", "Add"}, both},
		{"own hook", "#!/bin/sh\ntrue\n", false, []string{"-m", "Add"}, both},
		{"editor", hk, false, nil, []string{"commit-msg", "Typed"}},
		{"editor, no hook", "", false, nil, []string{"pre-commit", "commit-msg", "Typed"}},
		{"all files", hk, false, []string{"-a", "-m", "Add"}, []string{"commit-msg", "Add"}},
		{"edit", "", false, []string{"-e", "-m", "Add"}, []string{"pre-commit", "commit-msg", "Typed"}},
	} {
		s := newCommitSim(t, "passed")
		if c.hook != "" {
			writeFile(t, filepath.Join(s.hooksDir, "pre-commit"), c.hook, 0o755)
		}
		code, out := s.run(t, c.args...)
		call := []string{"git", "commit"}
		if c.skips {
			call = append(call, noVerify)
		}
		want := strings.Join(append(call, c.args...), " ")
		if code != ExitOK || !slices.Equal(s.git.calls, []string{want}) || !slices.Equal(s.runs(t), c.ran) {
			t.Errorf("%s: code %d, calls %q, ran %q, out %s", c.name, code, s.git.calls, s.runs(t), out)
		}
	}
}

func TestCommitStopsOnABadStep(t *testing.T) {
	s := newCommitSim(t, "failed")
	if code, out := s.run(t, "-m", "Add"); code != ExitLint || len(s.git.calls) != 0 {
		t.Fatalf("code %d, calls %q, out %s", code, s.git.calls, out)
	}
	s = newCommitSim(t, "passed")
	t.Setenv("PATH", t.TempDir())
	if code, out := s.run(t, "-m", "Add"); code != ExitUnavailable || len(s.git.calls) != 0 {
		t.Fatalf("no hk: code %d, calls %q, out %s", code, s.git.calls, out)
	}
}

func TestCommitRunsAgainWhenTheTreeChanges(t *testing.T) {
	s := newCommitSim(t, "passed")
	s.tree = []string{"one", "two"}
	if code, out := s.run(t, "-m", "Add"); code != ExitOK || len(s.git.calls) != 1 || len(s.runs(t)) != 4 {
		t.Fatalf("code %d, ran %q, out %s", code, s.runs(t), out)
	}
	s = newCommitSim(t, "passed")
	s.tree = []string{"one", "two", "three"}
	if code, out := s.run(t, "-m", "Add"); code != ExitFail || len(s.git.calls) != 0 {
		t.Fatalf("code %d, calls %q, out %s", code, s.git.calls, out)
	}
}

func TestCommitReportsABadMessageAfterTheEditor(t *testing.T) {
	s := newCommitSim(t, "failed")
	writeFile(t, filepath.Join(s.hooksDir, "pre-commit"), "#!/bin/sh\nexec hk run pre-commit\n", 0o755)
	if code, out := s.run(t); code != ExitLint || len(s.git.calls) != 1 || !strings.Contains(out, "--amend") {
		t.Fatalf("code %d, calls %q, out %s", code, s.git.calls, out)
	}
	// Git made no commit, so there is no new message to check.
	s = newCommitSim(t, "failed")
	s.heads = []string{"a"}
	writeFile(t, filepath.Join(s.hooksDir, "pre-commit"), "#!/bin/sh\nexec hk run pre-commit\n", 0o755)
	if code, out := s.run(t); code != ExitOK || len(s.runs(t)) != 0 {
		t.Fatalf("no commit: code %d, out %s", code, out)
	}
}

// A script of git can reach hk without the words that vcs looks for.
func TestCommitTellsHKToSkipWhatVCSRan(t *testing.T) {
	t.Setenv("HK_SKIP_HOOK", "post-commit")
	s := newCommitSim(t, "passed")
	writeFile(t, filepath.Join(s.hooksDir, "pre-commit"), "#!/bin/sh\nexec \"$HK\" run pre-commit\n", 0o755)
	if code, out := s.run(t, "-m", "Add"); code != ExitOK || s.skipped != "post-commit,pre-commit,commit-msg" {
		t.Fatalf("code %d, skipped %q, out %s", code, s.skipped, out)
	}
	if got := os.Getenv("HK_SKIP_HOOK"); got != "post-commit" {
		t.Fatalf("not restored: %q", got)
	}
}
