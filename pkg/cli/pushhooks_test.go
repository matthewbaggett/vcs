package cli

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func newPushSim(t *testing.T, status string) *commitSim {
	t.Helper()
	s := newCommitSim(t, status)
	s.verb = "push"
	s.git.upstream = "origin/feature/x"
	writeFile(t, filepath.Join(s.bin, "hk.push"), "", 0o644)
	return s
}

func TestPushRunsPrePushOnce(t *testing.T) {
	hk := "#!/bin/sh\nexec hk run pre-push \"$@\"\n"
	for _, c := range []struct {
		name, hook string
		skips      bool
		args, ran  []string
	}{
		{"no hook", "", true, nil, []string{"pre-push"}},
		{"hk hook", hk, true, []string{"origin", "feature/x"}, []string{"pre-push"}},
		{"own hook", "#!/bin/sh\ntrue\n", false, nil, []string{"pre-push"}},
		{"other ref, hk hook", hk, false, []string{"origin", "other"}, nil},
		{"tags, no hook", "", false, []string{"--tags"}, []string{"pre-push"}},
		{"delete", "", false, []string{"origin", "--delete", "old"}, nil},
	} {
		s := newPushSim(t, "passed")
		if c.hook != "" {
			writeFile(t, filepath.Join(s.hooksDir, "pre-push"), c.hook, 0o755)
		}
		code, out := s.run(t, c.args...)
		call := []string{"git", "push"}
		if c.skips {
			call = append(call, noVerify)
		}
		want := strings.Join(append(call, c.args...), " ")
		if code != ExitOK || !slices.Equal(s.git.calls, []string{want}) || !slices.Equal(s.runs(t), c.ran) {
			t.Errorf("%s: code %d, calls %q, ran %q, out %s", c.name, code, s.git.calls, s.runs(t), out)
		}
	}
}

func TestPushStopsOnABadStep(t *testing.T) {
	s := newPushSim(t, "failed")
	if code, out := s.run(t); code != ExitLint || len(s.git.calls) != 0 {
		t.Fatalf("code %d, calls %q, out %s", code, s.git.calls, out)
	}
}

func TestPushTellsHKToSkipWhatVCSRan(t *testing.T) {
	t.Setenv("HK_SKIP_HOOK", "")
	s := newPushSim(t, "passed")
	writeFile(t, filepath.Join(s.hooksDir, "pre-push"), "#!/bin/sh\nexec \"$HK\" run pre-push\n", 0o755)
	if code, out := s.run(t); code != ExitOK || s.skipped != "pre-push" {
		t.Fatalf("code %d, skipped %q, out %s", code, s.skipped, out)
	}
}

func TestPRCreateRunsPrePushForAnUnpushedCommit(t *testing.T) {
	for _, c := range []struct {
		name, head, ahead string
		want              int
		ran               int
	}{
		{"unpushed", "feature/x", "1", ExitLint, 1},
		{"pushed", "feature/x", "0", ExitOK, 0},
		{"other branch", "feature/y", "1", ExitOK, 0},
	} {
		s := newPushSim(t, "failed")
		var out strings.Builder
		env := Env{Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }}
		env.Exec = func(ctx context.Context, name string, a []string, stdout, stderr io.Writer) int {
			if len(a) > 0 && a[0] == "rev-list" {
				_, _ = io.WriteString(stdout, c.ahead+"\n")
				return 0
			}
			return s.git.exec(ctx, name, a, stdout, stderr)
		}
		if code := beforePR(context.Background(), c.head, env); code != c.want || len(s.runs(t)) != c.ran {
			t.Errorf("%s: code %d, ran %q, out %s", c.name, code, s.runs(t), out.String())
		}
	}
}
