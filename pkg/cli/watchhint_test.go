package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

type pulls struct {
	fake
	list []forge.PRInfo
	err  error
}

func (p pulls) PRList(context.Context, forge.ListFilter) ([]forge.PRInfo, error) {
	return p.list, p.err
}

func (p pulls) IssueList(context.Context, forge.ListFilter) ([]forge.IssueInfo, error) {
	return nil, nil
}

func (p pulls) IssueView(context.Context, int) (forge.IssueInfo, error) {
	return forge.IssueInfo{}, nil
}

func TestPushWatchReminder(t *testing.T) {
	open := pulls{list: []forge.PRInfo{{Number: 7, Head: "feature/x"}, {Number: 12, Head: "feature/x"}, {Number: 3, Head: "fix/y"}}}
	cases := []struct {
		name string
		c    forge.Client
		args []string
		want []string
	}{
		{"a branch with a pull request", open, []string{"push"}, []string{"watch: vcs pr watch 12"}},
		{"a branch with none", pulls{}, []string{"push"}, []string{"watch: vcs ci runs --branch feature/x --limit 5"}},
		{"the list fails", pulls{err: errors.New("no")}, []string{"push"}, []string{"watch: vcs ci runs --branch feature/x"}},
		{"a driver with no list", fake{}, []string{"push"}, []string{"watch: vcs ci runs --branch feature/x"}},
		{"named refspecs", open, []string{"push", "origin", "HEAD:refs/heads/fix/y", "v1.2.3"}, []string{"vcs pr watch 3", "--branch v1.2.3 "}},
		{"a delete", open, []string{"push", "origin", "--delete", "fix/y"}, nil},
		{"a delete by refspec", open, []string{"push", "origin", ":fix/y"}, nil},
		{"a dry run", open, []string{"push", "--dry-run"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &gitSim{branch: "feature/x", top: t.TempDir(), remote: "https://git.example/o/r.git"}
			code, said := gitRunForge(t, s, c.c, c.args...)
			if code != ExitOK {
				t.Fatalf("%d %q", code, said)
			}
			if got := strings.Count(said, watchReminder); got != len(c.want) {
				t.Errorf("%d reminders, want %d: %q", got, len(c.want), said)
			}
			for _, w := range c.want {
				if !strings.Contains(said, w) {
					t.Errorf("no %q in %q", w, said)
				}
			}
		})
	}
}

func TestPushThatFailsGivesNoReminder(t *testing.T) {
	s := &gitSim{branch: "feature/x", top: t.TempDir(), remote: "https://git.example/o/r.git", fail: map[string]int{"git push -u origin feature/x": 1}}
	if code, said := gitRunForge(t, s, pulls{}, "push"); code == ExitOK || strings.Contains(said, watchReminder) {
		t.Errorf("%d %q", code, said)
	}
}

func TestPRCreateWatchReminder(t *testing.T) {
	code, out, errs := run(t, fake{}, nil, false, "pr", "create", "A change", "--head", "fix/a", "--body", "Text.")
	if code != ExitOK || !strings.Contains(errs, "watch: vcs pr watch ") || strings.Contains(out, watchReminder) {
		t.Errorf("%d %q %q", code, out, errs)
	}
	_, _, errs = run(t, fake{}, nil, false, "pr", "create", "A change", "--head", "fix/a", "--body", "Text.", "--repo", "o/other", "--host", "git.other")
	if !strings.Contains(errs, " --host git.other --repo o/other") {
		t.Errorf("another repo: %q", errs)
	}
}

func TestWatchReminderUnderClaude(t *testing.T) {
	for set, want := range map[string]bool{"1": true, "": false} {
		_, _, errs := run(t, fake{}, map[string]string{"CLAUDECODE": set}, false, "pr", "create", "A change", "--head", "fix/a", "--body", "Text.")
		if got := strings.Contains(errs, "(run this under Monitor)"); got != want || !strings.Contains(errs, "watch: vcs pr watch ") {
			t.Errorf("CLAUDECODE=%q: %q", set, errs)
		}
	}
}
