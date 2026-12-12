package cli

import (
	"strings"
	"testing"
)

func stashSim(t *testing.T) *gitSim {
	t.Helper()
	return &gitSim{branch: "feature/x", top: t.TempDir(), stashes: []string{
		"stash@{0}\t1111111111111111111111111111111111111111\tOn feature/x: parked the retry",
		"stash@{1}\t2222222222222222222222222222222222222222\tOn fix/y: old idea",
	}}
}

func TestGitStashPush(t *testing.T) {
	s := stashSim(t)
	if code, _, _ := gitRun(t, s, "stash", "push", "-m", "parked work"); code != ExitOK || strings.Join(s.calls, "|") != "git stash push -m parked work" {
		t.Errorf("push: %d %v", code, s.calls)
	}
	s = stashSim(t)
	if code, _, _ := gitRun(t, s, "stash", "push", "-u", "-m", "with new files"); code != ExitOK || strings.Join(s.calls, "|") != "git stash push --include-untracked -m with new files" {
		t.Errorf("push -u: %d %v", code, s.calls)
	}
	for _, a := range [][]string{
		{"stash", "push"}, {"stash", "push", "-u"}, {"stash", "push", "-m"}, {"stash", "push", "-m", ""},
		{"stash", "push", "-m", "x", "-a"}, {"stash", "push", "-m", "x", "stray"}, {"stash", "push", "--all", "-m", "x"},
	} {
		s := stashSim(t)
		if code, _, e := gitRun(t, s, a...); code != ExitUsage || len(s.calls) != 0 {
			t.Errorf("%v: want usage, got %d %v %q", a, code, s.calls, e)
		}
	}
	s = stashSim(t)
	if code, _, e := gitRun(t, s, "stash", "push", "-m", "Co-Authored-By: Claude <noreply@anthropic.com>"); code != ExitLint || len(s.calls) != 0 || !strings.Contains(e, "guard") {
		t.Errorf("credit: %d %v %q", code, s.calls, e)
	}
	s = stashSim(t)
	s.fail = map[string]int{"git stash push": 1}
	if code, _, _ := gitRun(t, s, "stash", "push", "-m", "x"); code != ExitFail {
		t.Errorf("git failure: %d", code)
	}
}

func TestGitStashReadOnly(t *testing.T) {
	s := stashSim(t)
	if code, _, _ := gitRun(t, s, "stash", "list"); code != ExitOK || strings.Join(s.calls, "|") != "git stash list" {
		t.Errorf("list: %d %v", code, s.calls)
	}
	s = stashSim(t)
	if code, _, _ := gitRun(t, s, "stash", "show"); code != ExitOK || strings.Join(s.calls, "|") != "git stash show --patch stash@{0}" {
		t.Errorf("show: %d %v", code, s.calls)
	}
	s = stashSim(t)
	if code, _, _ := gitRun(t, s, "stash", "show", "stash@{1}"); code != ExitOK || strings.Join(s.calls, "|") != "git stash show --patch stash@{1}" {
		t.Errorf("show ref: %d %v", code, s.calls)
	}
	for _, a := range [][]string{{"stash", "list", "x"}, {"stash", "show", "-x"}, {"stash", "show", "HEAD"}, {"stash", "show", "stash@{0}", "stash@{1}"}} {
		s := stashSim(t)
		if code, _, _ := gitRun(t, s, a...); code != ExitUsage || len(s.calls) != 0 {
			t.Errorf("%v: want usage, got %d %v", a, code, s.calls)
		}
	}
}

func TestGitStashApply(t *testing.T) {
	s := stashSim(t)
	if code, _, _ := gitRun(t, s, "stash", "apply", "stash@{1}"); code != ExitOK || strings.Join(s.calls, "|") != "git stash apply stash@{1}" {
		t.Errorf("apply: %d %v", code, s.calls)
	}
	for _, a := range [][]string{{"stash", "apply"}, {"stash", "apply", "-x"}, {"stash", "apply", "main"}, {"stash", "apply", "stash@{0}", "stash@{1}"}, {"stash", "apply", "--index", "stash@{0}"}} {
		s := stashSim(t)
		if code, _, _ := gitRun(t, s, a...); code != ExitUsage || len(s.calls) != 0 {
			t.Errorf("%v: want usage, got %d %v", a, code, s.calls)
		}
	}
	s = stashSim(t)
	if code, _, e := gitRun(t, s, "stash", "apply", "stash@{9}"); code != ExitFail || len(s.calls) != 0 || !strings.Contains(e, "no stash stash@{9}") {
		t.Errorf("missing: %d %v %q", code, s.calls, e)
	}
}

func TestGitStashDropAndPop(t *testing.T) {
	for _, verb := range []string{"drop", "pop"} {
		s := stashSim(t)
		code, out, _ := gitRun(t, s, "stash", verb, "stash@{1}")
		if code != ExitOK || strings.Join(s.calls, "|") != "git stash "+verb+" stash@{1}" {
			t.Errorf("%s: %d %v", verb, code, s.calls)
		}
		for _, want := range []string{"stash@{1}", "fix/y", "old idea", "2222222"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: output lacks %q: %q", verb, want, out)
			}
		}
		for _, a := range [][]string{
			{"stash", verb}, {"stash", verb, "-x"}, {"stash", verb, "--all"}, {"stash", verb, "stash@{0}", "stash@{1}"},
			{"stash", verb, "main"}, {"stash", verb, "stash"}, {"stash", verb, "2222222222222222222222222222222222222222"}, {"stash", verb, "stash@{x}"},
		} {
			s := stashSim(t)
			if code, _, _ := gitRun(t, s, a...); code != ExitUsage || len(s.calls) != 0 {
				t.Errorf("%v: want usage, got %d %v", a, code, s.calls)
			}
		}
		s = stashSim(t)
		if code, _, e := gitRun(t, s, "stash", verb, "stash@{7}"); code != ExitFail || len(s.calls) != 0 || !strings.Contains(e, "no stash stash@{7}") {
			t.Errorf("%s missing: %d %v %q", verb, code, s.calls, e)
		}
		s = stashSim(t)
		s.fail = map[string]int{"git stash " + verb: 1}
		if code, _, _ := gitRun(t, s, "stash", verb, "stash@{0}"); code != ExitFail {
			t.Errorf("%s git failure: %d", verb, code)
		}
	}
}

func TestGitStashRefused(t *testing.T) {
	for _, a := range [][]string{{"stash", "clear"}, {"stash"}, {"stash", "branch", "x"}, {"stash", "create"}, {"stash", "store"}, {"stash", "-p"}} {
		s := stashSim(t)
		if code, _, _ := gitRun(t, s, a...); code != ExitUsage || len(s.calls) != 0 {
			t.Errorf("%v: want usage, got %d %v", a, code, s.calls)
		}
	}
	s := stashSim(t)
	if _, _, e := gitRun(t, s, "stash", "clear"); !strings.Contains(e, "never offers clear") {
		t.Errorf("clear gives no reason: %q", e)
	}
	// -C passes through.
	s = stashSim(t)
	if code, _, _ := gitRun(t, s, "-C", "/x", "stash", "list"); code != ExitOK || s.dir != "/x" {
		t.Errorf("-C: %d %q", code, s.dir)
	}
}
