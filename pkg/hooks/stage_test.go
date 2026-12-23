package hooks

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const stagePkl = `hooks {
    ["pre-commit"] {
        steps {
            ["passes"] { check = "true" }
            ["skips"] { glob = "*.yml"; check = "true" }
        }
    }
    ["commit-msg"] {
        steps {
            ["fails"] { check = "echo the-reason; exit 3" }
        }
    }
    ["pre-push"] {
        steps {
            ["no-tool"] { check = "nosuchtool-for-this-test" }
        }
    }
}
`

// realProject is a repository with one commit and an hk.pkl. It skips without hk.
func realProject(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("hk"); err != nil {
		t.Skip("hk is not on PATH")
	}
	isolateGit(t)
	root := t.TempDir()
	gitIn(t, root, "init")
	commit(t, root, "first")
	write(t, filepath.Join(root, "hk.pkl"), stagePkl, 0o644)
	gitIn(t, root, "add", "hk.pkl")
	return root
}

func states(r Report) string {
	var out []string
	for _, s := range r.Steps {
		out = append(out, s.Name+"="+s.State+" "+s.Fix)
	}
	return strings.Join(out, "; ")
}

func TestRunStageWithHk(t *testing.T) {
	root := realProject(t)
	msg := filepath.Join(t.TempDir(), "msg")
	write(t, msg, "a message\n", 0o644)

	for stage, want := range map[string]string{
		"pre-commit": "passes=ok ; skips=skipped ",
		"commit-msg": "fails=failed ",
		"pre-push":   "no-tool=not run mise install",
	} {
		req := StageRequest{Root: root, Stage: stage}
		if stage == "commit-msg" {
			req.MessageFile = msg
		}
		if stage == "pre-push" {
			req.All = true
		}
		rep, err := RunStage(context.Background(), req)
		if err != nil || states(rep) != want {
			t.Errorf("%s: got %q, %v", stage, states(rep), err)
		}
		if stage == "commit-msg" && !strings.Contains(rep.Steps[0].Output, "the-reason") {
			t.Errorf("output %q", rep.Steps[0].Output)
		}
	}

	if _, err := RunStage(context.Background(), StageRequest{Root: root, Stage: "post-merge"}); !errors.Is(err, ErrNotRun) {
		t.Errorf("undeclared: %v", err)
	}
}

func TestRunStageReadsTheResult(t *testing.T) {
	for name, tc := range map[string]struct {
		script, want string
		notRun       bool
	}{
		"container": {`echo '{"status":"failed","steps":[{"name":"a","status":"failed","output":"service \"php\" is not running"},{"name":"b","status":"cancelled"}]}'; exit 1`,
			"a=not run make up; b=not run ", false},
		"failed with no step": {`echo '{"status":"failed","failure":"boom","steps":[]}'; exit 1`, "", true},
		"not JSON":            {`echo nonsense`, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			fakeHK(t, tc.script+"\n")
			rep, err := RunStage(context.Background(), StageRequest{Root: project(t), Stage: "pre-commit", All: true})
			if errors.Is(err, ErrNotRun) != tc.notRun || states(rep) != tc.want {
				t.Fatalf("got %q, %v", states(rep), err)
			}
		})
	}
}

func TestRunStageCannotStart(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, root := range []string{t.TempDir(), project(t)} {
		if _, err := RunStage(context.Background(), StageRequest{Root: root, Stage: "pre-commit"}); !errors.Is(err, ErrNotRun) {
			t.Fatalf("got %v", err)
		}
	}
}

func TestMiseTools(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "mise"), "#!/bin/sh\necho /tools/a\necho /tools/b\n", 0o755)
	t.Setenv("PATH", bin)
	got := miseTools(context.Background(), t.TempDir())
	if len(got) != 1 || got[0] != "PATH=/tools/a:/tools/b:"+bin {
		t.Fatalf("got %v", got)
	}
}
