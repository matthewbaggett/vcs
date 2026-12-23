package cli

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// These tests run the real git, because the answer depends on the commit graph.
func realGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// pullRepos makes an origin and two clones of it. The second clone adds one commit to main.
func pullRepos(t *testing.T) (behind, other string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "t")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "t@example.test")
	}
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	behind, other = filepath.Join(root, "behind"), filepath.Join(root, "other")
	realGit(t, root, "init", "-q", "--bare", "-b", "main", origin)
	realGit(t, root, "clone", "-q", origin, other)
	realGit(t, other, "commit", "-q", "--allow-empty", "-m", "one")
	realGit(t, other, "push", "-q", "origin", "main")
	realGit(t, root, "clone", "-q", origin, behind)
	realGit(t, other, "commit", "-q", "--allow-empty", "-m", "two")
	realGit(t, other, "push", "-q", "origin", "main")
	return behind, other
}

func runPull(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out strings.Builder
	env := Env{Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }}
	env.Exec = func(ctx context.Context, name string, a []string, stdout, stderr io.Writer) int {
		cmd := exec.CommandContext(ctx, name, a...)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			return 1
		}
		return 0
	}
	v, ok := Find("git", "pull")
	if !ok {
		t.Fatal("no git pull")
	}
	return gitVerb(context.Background(), v, args, env), out.String()
}

func TestPullMovesMainForward(t *testing.T) {
	behind, other := pullRepos(t)
	code, out := runPull(t, "-C", behind)
	if code != ExitOK || realGit(t, behind, "rev-parse", "HEAD") != realGit(t, other, "rev-parse", "HEAD") {
		t.Fatalf("code %d, out %s", code, out)
	}
	if code, out := runPull(t, "-C", behind); code != ExitOK || !strings.Contains(out, "already at the tip") {
		t.Fatalf("second run: code %d, out %s", code, out)
	}
}

func TestPullKeepsABranchWithALocalCommit(t *testing.T) {
	behind, _ := pullRepos(t)
	realGit(t, behind, "commit", "-q", "--allow-empty", "-m", "local work")
	head := realGit(t, behind, "rev-parse", "HEAD")
	code, out := runPull(t, "-C", behind)
	if code != ExitFail || !strings.Contains(out, "origin lacks") || !strings.Contains(out, "local work") {
		t.Fatalf("code %d, out %s", code, out)
	}
	if got := realGit(t, behind, "rev-parse", "HEAD"); got != head {
		t.Fatalf("main moved to %s", got)
	}
}

func TestPullStops(t *testing.T) {
	behind, _ := pullRepos(t)
	if code, out := runPull(t, "-C", behind, "origin"); code != ExitUsage {
		t.Errorf("argument: code %d, out %s", code, out)
	}
	realGit(t, behind, "switch", "-q", "-c", "feature/new")
	if code, out := runPull(t, "-C", behind); code != ExitFail {
		t.Errorf("no branch on origin: code %d, out %s", code, out)
	}
	realGit(t, behind, "switch", "-q", "--detach")
	if code, out := runPull(t, "-C", behind); code != ExitFail || !strings.Contains(out, "detached") {
		t.Errorf("detached: code %d, out %s", code, out)
	}
}
