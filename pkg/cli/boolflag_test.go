package cli

import (
	"context"
	"io"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// Each boolean flag refuses a value, so that --<flag>=false never reads as true.
func TestBooleanFlagRefusesValue(t *testing.T) {
	for name := range boolean {
		for _, val := range []string{"=false", "=true", "=0", "="} {
			if _, err := parse([]string{"--" + name + val}); err == nil || err.Error() != "--"+name+" takes no value" {
				t.Errorf("--%s%s: %v", name, val, err)
			}
		}
		if o, err := parse([]string{"--" + name}); err != nil || o.flags[name] != "true" {
			t.Errorf("--%s: %v %v", name, o.flags, err)
		}
	}
}

// The refusal comes before any call to the forge or to git.
func TestBooleanFlagValueStopsBeforeAnyCall(t *testing.T) {
	for _, args := range [][]string{
		{"pr", "create", "T", "--head", "fix/a", "--body", "b", "--draft=false"},
		{"pr", "merge", "1", "--delete-branch=false"},
		{"pr", "tick", "--merge=false"},
		{"release", "edit", "v1", "--publish=false"},
	} {
		var errs strings.Builder
		env := Env{Stdout: io.Discard, Stderr: &errs, Getenv: func(string) string { return "" },
			RemoteURL: func() (string, error) { t.Error("remote read"); return "", nil },
			NewClient: func(string, string) (forge.Client, error) { t.Error("forge call"); return fake{}, nil },
			Exec:      func(context.Context, string, []string, io.Writer, io.Writer) int { t.Error("git call"); return 0 }}
		if code := Run(context.Background(), args, env); code != ExitUsage || !strings.Contains(errs.String(), "takes no value") {
			t.Errorf("%v: %d %q", args, code, errs.String())
		}
	}
}

// The git verbs pass a flag with a value to git as it is.
func TestGitVerbsKeepFlagValues(t *testing.T) {
	s := &gitSim{branch: "feature/x", top: t.TempDir()}
	if code, _, errs := gitRun(t, s, "merge", "--stat=true", "origin/main"); code != ExitOK || s.calls[0] != "git merge --stat=true origin/main" {
		t.Errorf("%d %q %v", code, errs, s.calls)
	}
}
