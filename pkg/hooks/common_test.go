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

// fakeTools puts scripts alone ahead of git on PATH. Each one passes, unless its name is in bad.
func fakeTools(t *testing.T, names []string, bad ...string) {
	t.Helper()
	bin := t.TempDir()
	for _, n := range names {
		script := "#!/bin/sh\nexit 0\n"
		if slices.Contains(bad, n) {
			script = "#!/bin/sh\necho " + n + " found a fault\nexit 1\n"
		}
		write(t, filepath.Join(bin, n), script, 0o755)
	}
	git := filepath.Join(bin, "git")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, git); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func ran(r Report) string {
	var out []string
	for _, s := range r.Steps {
		out = append(out, s.Name+"="+s.State)
	}
	return strings.Join(out, ",")
}

func TestRunCommonPicksTheChecksOfTheFiles(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"a.sh", "Dockerfile", ".github/workflows/ci.yml", "b.txt"} {
		write(t, filepath.Join(root, f), "x\n", 0o644)
	}
	fakeTools(t, []string{"shellcheck", "hadolint", "actionlint"}, "hadolint")
	scope := Scope{Kind: ScopeStaged, Files: []string{"a.sh", "Dockerfile", ".github/workflows/ci.yml", "b.txt", "gone.sh"}}

	rep, err := RunCommon(context.Background(), root, "pre-commit", scope)
	want := "shellcheck=ok,hadolint=failed,actionlint=ok,yamllint=not run"
	if err != nil || ran(rep) != want || !strings.Contains(rep.Steps[3].Fix, `yamllint = "off"`) {
		t.Fatalf("err %v, steps %s, fix %q", err, ran(rep), rep.Steps[3].Fix)
	}

	write(t, filepath.Join(root, ".vcs.toml"), "[checks]\nhadolint = \"warn\"\nyamllint = \"off\"\n", 0o644)
	rep, err = RunCommon(context.Background(), root, "pre-commit", scope)
	want = "shellcheck=ok,hadolint=warning,actionlint=ok,yamllint=skipped"
	if err != nil || ran(rep) != want {
		t.Fatalf("switches: err %v, steps %s", err, ran(rep))
	}

	for _, text := range []string{"[checks]\nshelcheck = \"off\"\n", "[checks]\nshellcheck = \"no\"\n", "[checks\n"} {
		write(t, filepath.Join(root, ".vcs.toml"), text, 0o644)
		if _, err := RunCommon(context.Background(), root, "pre-commit", scope); err == nil {
			t.Errorf("%q passed", text)
		}
	}
}

func TestRunCommonFindsASecretInTheAddedLines(t *testing.T) {
	isolateGit(t)
	root := t.TempDir()
	// The parts keep the scan of this repository from reading a key here.
	key := "AKIA" + strings.Repeat("A", 16)
	gitIn(t, root, "init", "-q", "-b", "main")
	save := func(text string) {
		write(t, filepath.Join(root, "old.txt"), text, 0o644)
		gitIn(t, root, "add", "old.txt")
		gitIn(t, root, "commit", "-m", "change")
	}
	save(key + "\n")
	base := strings.TrimSpace(gitIn(t, root, "rev-parse", "HEAD"))
	save(key + "\nmore\n")

	ranged := Scope{Kind: ScopeRange, Base: base, Files: []string{"old.txt"}}
	rep, err := RunCommon(context.Background(), root, "pre-push", ranged)
	if err != nil || ran(rep) != "secrets=ok" {
		t.Fatalf("an old line: err %v, steps %s", err, ran(rep))
	}
	rep, err = RunCommon(context.Background(), root, "pre-push", tree("test"))
	if err != nil || ran(rep) != "secrets=failed" || strings.Contains(rep.Steps[0].Output, key) {
		t.Fatalf("the tree: err %v, steps %s", err, ran(rep))
	}
}

func TestRunCommonTestsTheChangedPackagesAndTheirImporters(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "go.mod"), "module m\n\ngo 1.22\n", 0o644)
	write(t, filepath.Join(root, "a", "a.go"), "package a\n\nconst A = 1\n", 0o644)
	write(t, filepath.Join(root, "b", "b.go"), "package b\n\nimport \"m/a\"\n\nconst B = a.A\n", 0o644)
	write(t, filepath.Join(root, "c", "c.go"), "package c\n", 0o644)
	c := commonRun{ctx: context.Background(), root: root, scope: Scope{Kind: ScopeStaged}}

	if got := c.affected([]string{"a/a.go"}); !slices.Equal(got, []string{"m/a", "m/b"}) {
		t.Errorf("a: %q", got)
	}
	if got := c.affected([]string{"go.mod"}); !slices.Equal(got, []string{"./..."}) {
		t.Errorf("go.mod: %q", got)
	}
}
