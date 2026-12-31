package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// The script of a project can accept the branch of a bot, which has a dot in its name.
func TestGitBotBranch(t *testing.T) {
	const bot = "renovate/github.com-wailsapp-wails-v3-3.x"
	s := scriptSim(t, map[string][]int{"lint-branch-name.sh": {0}})
	s.branch = bot
	if code, _, errb := gitRun(t, s, "commit", "-m", "A"); code != ExitOK {
		t.Errorf("commit: %d %q", code, errb)
	}
	for _, args := range [][]string{{"branch", "create", bot}, {"branch", "rename", bot}} {
		s = scriptSim(t, map[string][]int{"lint-branch-name.sh": {0}})
		if code, _, errb := gitRun(t, s, args...); code != ExitOK {
			t.Errorf("%v: %d %q", args, code, errb)
		}
	}
	s = scriptSim(t, map[string][]int{"lint-branch-name.sh": {1}})
	s.branch = bot
	if code, _, errb := gitRun(t, s, "commit", "-m", "A"); code != ExitFail || len(s.calls) != 0 || !strings.Contains(errb, "Rename the branch") {
		t.Errorf("script refuses: %d %v %q", code, s.calls, errb)
	}
	s = &gitSim{branch: bot, top: t.TempDir()}
	if code, _, _ := gitRun(t, s, "commit", "-m", "A"); code != ExitFail || len(s.calls) != 0 {
		t.Errorf("no script: %d %v", code, s.calls)
	}
}

// A script that accepts each name does not open main, or the default branch.
func TestGitProtectedWithScript(t *testing.T) {
	for _, name := range []string{"main", "master", "Main", "MASTER", "heads/main", "refs/heads/main", "Refs/Heads/Main", "heads/master"} {
		s := scriptSim(t, map[string][]int{"lint-branch-name.sh": {0}})
		if code, _, _ := gitRun(t, s, "branch", "create", name); code != ExitFail || len(s.calls) != 0 {
			t.Errorf("create %s: %d %v", name, code, s.calls)
		}
		s = scriptSim(t, map[string][]int{"lint-branch-name.sh": {0}})
		s.branch = name
		if code, _, _ := gitRun(t, s, "commit", "-m", "A"); code != ExitFail || len(s.calls) != 0 {
			t.Errorf("commit on %s: %d %v", name, code, s.calls)
		}
	}
}

// A script that accepts each name does not open a name outside the shape.
func TestGitShapeWithScript(t *testing.T) {
	for _, name := range []string{"ComfyUI/A_fix", "wip", "renovate/major/x", "renovate/.x", "renovate/x.", "renovate/x..y", "renovate/x.lock"} {
		s := scriptSim(t, map[string][]int{"lint-branch-name.sh": {0}})
		if code, _, _ := gitRun(t, s, "branch", "create", name); code != ExitFail || len(s.calls) != 0 {
			t.Errorf("create %s: %d %v", name, code, s.calls)
		}
		s = scriptSim(t, map[string][]int{"lint-branch-name.sh": {0}})
		s.branch = name
		if code, _, _ := gitRun(t, s, "commit", "-m", "A"); code != ExitFail || len(s.calls) != 0 {
			t.Errorf("commit on %s: %d %v", name, code, s.calls)
		}
	}
}

// A project's lint-branch-name.sh can add a branch type.
func TestGitProjectBranchType(t *testing.T) {
	s := scriptSim(t, map[string][]int{"lint-branch-name.sh": {0, 0}})
	if code, _, errb := gitRun(t, s, "branch", "create", "comfyui/a-fix"); code != ExitOK {
		t.Errorf("accepted type: %d %q", code, errb)
	}
	s = scriptSim(t, map[string][]int{"lint-branch-name.sh": {1, 1}})
	if code, _, _ := gitRun(t, s, "branch", "create", "junk/a-fix"); code != ExitFail || len(s.calls) != 0 {
		t.Errorf("refused type: %d %v", code, s.calls)
	}
	s = &gitSim{branch: "feature/x", top: t.TempDir()}
	if code, _, _ := gitRun(t, s, "branch", "create", "comfyui/a-fix"); code != ExitFail {
		t.Errorf("no script: %d", code)
	}
}

// pr create takes the added type too, but not for another repo named with --repo.
func TestPRCreateProjectBranchType(t *testing.T) {
	for _, c := range []struct {
		name   string
		script int
		extra  []string
		want   int
	}{
		{"accepted", 0, nil, ExitOK},
		{"refused", 1, nil, ExitLint},
		{"other repo", 0, []string{"--repo", "o/other"}, ExitLint},
	} {
		s := scriptSim(t, map[string][]int{"lint-branch-name.sh": {c.script, c.script}})
		var got string
		var out bytes.Buffer
		env := Env{
			Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }, Exec: s.exec,
			RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
			NewClient: func(string, string) (forge.Client, error) { return fake{comment: &got}, nil },
		}
		args := append([]string{"pr", "create", "Add a thing", "--head", "comfyui/a-fix", "--body", "Body."}, c.extra...)
		if code := Run(context.Background(), args, env); code != c.want {
			t.Errorf("%s: code %d, want %d, out %s", c.name, code, c.want, out.String())
		}
	}
}
