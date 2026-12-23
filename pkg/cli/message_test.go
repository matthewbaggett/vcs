package cli

import "testing"

func TestMessageReadsJoinedFlags(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-am", "One"}, "One"},
		{[]string{"-amOne"}, "One"},
		{[]string{"-sqm", "One", "-m", "Two"}, "One\n\nTwo"},
		{[]string{"-Xrename-threshold=50", "file"}, ""},
		{[]string{"-C", "-m"}, ""},
		{[]string{"--", "-am", "One"}, ""},
	} {
		if got, _ := message(c.args); got != c.want {
			t.Errorf("%q: %q, want %q", c.args, got, c.want)
		}
	}
}

func TestCommitRefusesACreditLineInJoinedFlagsAndTrailers(t *testing.T) {
	credit := "Co-Authored-By: Claude <noreply@anthropic.com>"
	for _, args := range [][]string{
		{"commit", "-am", "Add it\n\n" + credit},
		{"commit", "-m", "Add it", "--trailer", credit},
		{"commit", "-m", "Add it", "--trailer=Co-Authored-By=Claude <noreply@anthropic.com>"},
		{"commit", "--amend", "--no-edit", "--trailer", credit},
	} {
		s := &gitSim{branch: "feature/x", top: t.TempDir()}
		if code, _, errs := gitRun(t, s, args...); code != ExitLint || len(s.calls) != 0 {
			t.Errorf("%q: code %d, calls %q, errs %s", args, code, s.calls, errs)
		}
	}
}
