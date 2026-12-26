package hooks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gitIn runs a real git command in dir, with no user or system settings.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, v := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(v, "")
		if err := os.Unsetenv(v); err != nil {
			t.Fatal(err)
		}
	}
}

func commit(t *testing.T, dir, file string) {
	t.Helper()
	write(t, filepath.Join(dir, file), file, 0o644)
	gitIn(t, dir, "add", file)
	gitIn(t, dir, "commit", "-m", "add "+file)
}

// clone makes an origin with one commit, and returns a clone of it.
func clone(t *testing.T) string {
	t.Helper()
	isolateGit(t)
	origin, work := t.TempDir(), filepath.Join(t.TempDir(), "work")
	gitIn(t, origin, "init")
	commit(t, origin, "first")
	gitIn(t, ".", "clone", origin, work)
	return work
}

func check(t *testing.T, s Scope, kind, base, reason string, files ...string) {
	t.Helper()
	if s.Kind != kind || s.Base != base || s.Reason != reason || !slices.Equal(s.Files, files) {
		t.Fatalf("got %+v", s)
	}
}

func TestPushScopeWithAnUpstream(t *testing.T) {
	dir := clone(t)
	base := gitIn(t, dir, "rev-parse", "HEAD")
	commit(t, dir, "second")

	s := ResolveScope(context.Background(), dir, "pre-push")
	check(t, s, ScopeRange, base, "commits since @{upstream}", "second")
	if want := []string{"--from-ref", base, "--to-ref", "HEAD"}; !slices.Equal(s.Args(), want) {
		t.Fatalf("args %v", s.Args())
	}
	if want := []string{"BASE_SHA=" + base}; !slices.Equal(s.Env(), want) {
		t.Fatalf("env %v", s.Env())
	}
}

func TestPushScopeOfANewBranch(t *testing.T) {
	dir := clone(t)
	base := gitIn(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "switch", "--create", "feature/new")
	commit(t, dir, "with space")

	check(t, ResolveScope(context.Background(), dir, "pre-push"), ScopeRange, base, "commits since origin/main", "with space")

	// With no origin/HEAD, the name main still finds the base.
	gitIn(t, dir, "remote", "set-head", "origin", "--delete")
	check(t, ResolveScope(context.Background(), dir, "pre-push"), ScopeRange, base, "commits since origin/main", "with space")
}

func TestPushScopeAfterAMergeOfMain(t *testing.T) {
	dir := clone(t)
	gitIn(t, dir, "switch", "--create", "feature/new")
	commit(t, dir, "mine")
	gitIn(t, dir, "push", "-u", "origin", "feature/new")

	// main gets a file, and the branch merges it.
	gitIn(t, dir, "switch", "main")
	commit(t, dir, "theirs")
	// The same state as after a fetch of a newer main.
	gitIn(t, dir, "update-ref", "refs/remotes/origin/main", "main")
	main := gitIn(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "switch", "feature/new")
	gitIn(t, dir, "merge", "--no-edit", "main")

	check(t, ResolveScope(context.Background(), dir, "pre-push"), ScopeRange, main, "commits since origin/main", "mine")

	// Once the merge is on the remote, the upstream is the base again.
	gitIn(t, dir, "push")
	pushed := gitIn(t, dir, "rev-parse", "HEAD")
	commit(t, dir, "next")
	check(t, ResolveScope(context.Background(), dir, "pre-push"), ScopeRange, pushed, "commits since @{upstream}", "next")
}

func TestPushScopeWithNoRemote(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	gitIn(t, dir, "init")
	commit(t, dir, "first")

	s := ResolveScope(context.Background(), dir, "pre-push")
	check(t, s, ScopeTree, "", "whole tree (no upstream and no default branch)")
	if !slices.Equal(s.Args(), []string{"--all"}) || s.Env() != nil {
		t.Fatalf("args %v, env %v", s.Args(), s.Env())
	}
}

func TestPushScopeWithUnrelatedHistory(t *testing.T) {
	dir := clone(t)
	gitIn(t, dir, "switch", "--orphan", "feature/alone")
	commit(t, dir, "alone")

	check(t, ResolveScope(context.Background(), dir, "pre-push"), ScopeTree, "", "whole tree (no common commit with origin/main)")
}

func TestStagedScope(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	gitIn(t, dir, "init")
	write(t, filepath.Join(dir, "a"), "a", 0o644)
	gitIn(t, dir, "add", "a")

	// No commit yet, so there is no base.
	s := ResolveScope(context.Background(), dir, "pre-commit")
	check(t, s, ScopeStaged, "", "staged files", "a")
	if s.Args() != nil {
		t.Fatalf("args %v", s.Args())
	}

	gitIn(t, dir, "commit", "-m", "a")
	write(t, filepath.Join(dir, "b"), "b", 0o644)
	gitIn(t, dir, "add", "b")
	check(t, ResolveScope(context.Background(), dir, "commit-msg"), ScopeStaged, gitIn(t, dir, "rev-parse", "HEAD"), "staged files", "b")
}

func TestScopeWidensWhenItCannotTell(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	check(t, ResolveScope(context.Background(), dir, "pre-commit"), ScopeTree, "", "whole tree (git cannot list the staged files)")
	check(t, ResolveScope(context.Background(), dir, "post-merge"), ScopeTree, "", "whole tree (the stage post-merge has no narrow scope)")
}
