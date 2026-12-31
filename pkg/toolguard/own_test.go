package toolguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// linked makes a linked worktree of a new repository on branch.
func linked(t *testing.T, branch string) (main, tree string) {
	t.Helper()
	main = repo(t, "main")
	tree = filepath.Join(t.TempDir(), "tree")
	for _, args := range [][]string{
		{"-C", main, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "--allow-empty", "-m", "Start"},
		{"-C", main, "worktree", "add", "-q", "-b", branch, tree},
	} {
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return main, tree
}

// A worktree of the project is part of the project. A worktree of another repository is not.
func TestOnlyTheProjectsOwnScriptsRun(t *testing.T) {
	const refuse = "#!/bin/sh\necho ran the script\nexit 1\n"
	ownMain, ownTree := linked(t, "feature/own")
	_, otherTree := linked(t, "feature/other")
	vars := map[string]string{"AGENT_STANDARDS_BARE_GIT": "allow", "CLAUDE_PROJECT_DIR": ownMain}
	for _, tree := range []string{ownTree, otherTree} {
		write(t, filepath.Join(tree, "scripts", "lint-branch-name.sh"), refuse, 0o755)
		write(t, filepath.Join(tree, ".claude", "agent-standards", "hooks", "check-wiring.sh"), refuse, 0o755)
	}
	if got := bash(ownTree, "git commit -m 'Add it.'", vars); !strings.HasPrefix(got, "ran the script") {
		t.Errorf("own worktree: %q", got)
	}
	if got := bash(otherTree, "git commit -m 'Add it.'", vars); strings.Contains(got, "ran the script") {
		t.Errorf("another repository ran its script: %q", got)
	}
}
