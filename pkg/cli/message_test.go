package cli

import (
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/guard"
)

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

// Git takes the start of a long flag. vcs must read the same text and refuse the same flags.
func TestShortenedLongFlags(t *testing.T) {
	msg, found := message([]string{"--me=one", "--mess", "two", "--mes="})
	if !found || msg != "one\n\ntwo\n\n" {
		t.Errorf("message = %q, %v", msg, found)
	}
	if got := trailers([]string{"--trai=a=b", "--tr", "c: d"}); got != "a: b\nc: d" {
		t.Errorf("trailers = %q", got)
	}
	for _, f := range []string{"--forc", "--force-w", "--force-with=main", "--no-verif", "--no-veri"} {
		if len(guard.Push([]string{f})) == 0 {
			t.Errorf("push takes %s", f)
		}
	}
	for _, f := range []string{"--", "--quiet", "--no-verify-signatures", "--follow-tags", "-u"} {
		if r := guard.Push([]string{f}); len(r) != 0 {
			t.Errorf("push refuses %s: %v", f, r)
		}
	}
	var out strings.Builder
	g := gitRunner{env: Env{Stdout: &out, Stderr: &out}}
	if code := g.bypass([]string{"--no-verif"}, false); code != ExitUsage {
		t.Errorf("bypass code %d", code)
	}
}
