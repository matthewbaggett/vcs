package cli

import (
	"bytes"
	"context"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// A project's lint-branch-name.sh can add a branch type. It can not drop the shape.
func TestGitProjectBranchType(t *testing.T) {
	s := scriptSim(t, map[string][]int{"lint-branch-name.sh": {0, 0}})
	if code, _, errb := gitRun(t, s, "branch", "create", "comfyui/a-fix"); code != ExitOK {
		t.Errorf("accepted type: %d %q", code, errb)
	}
	s = scriptSim(t, map[string][]int{"lint-branch-name.sh": {1, 1}})
	if code, _, _ := gitRun(t, s, "branch", "create", "junk/a-fix"); code != ExitFail || len(s.calls) != 0 {
		t.Errorf("refused type: %d %v", code, s.calls)
	}
	s = scriptSim(t, map[string][]int{"lint-branch-name.sh": {0}})
	if code, _, _ := gitRun(t, s, "branch", "create", "ComfyUI/A_fix"); code != ExitFail || len(s.ran) != 0 {
		t.Errorf("bad shape: %d %v", code, s.ran)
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
