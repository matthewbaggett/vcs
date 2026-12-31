package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/guard"
)

// noFile reads no message file.
func noFile(path string) (string, string, error) { return "", path, nil }

// creditLine is an AI credit line, for the tests that must refuse one.
const creditLine = "Co-Authored-By: Claude <noreply@anthropic.com>"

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
		if got, _, _, _ := message(c.args, noFile); got != c.want {
			t.Errorf("%q: %q, want %q", c.args, got, c.want)
		}
	}
}

func TestCommitRefusesACreditLineInJoinedFlagsAndTrailers(t *testing.T) {
	for _, args := range [][]string{
		{"commit", "-am", "Add it\n\n" + creditLine},
		{"commit", "-m", "Add it", "--trailer", creditLine},
		{"commit", "-m", "Add it", "--trailer=Co-Authored-By=Claude <noreply@anthropic.com>"},
		{"commit", "--amend", "--no-edit", "--trailer", creditLine},
	} {
		s := &gitSim{branch: "feature/x", top: t.TempDir()}
		if code, _, errs := gitRun(t, s, args...); code != ExitLint || len(s.calls) != 0 {
			t.Errorf("%q: code %d, calls %q, errs %s", args, code, s.calls, errs)
		}
	}
}

// pipedCommit runs one git verb with a message on standard input. It returns the exit code and
// the text that git read from the file in place of it.
func pipedCommit(t *testing.T, stdin string, args ...string) (code int, sent string, calls []string) {
	t.Helper()
	s := &gitSim{branch: "feature/x", top: t.TempDir()}
	var out bytes.Buffer
	env := Env{Stdout: &out, Stderr: &out, Stdin: strings.NewReader(stdin), Getenv: func(string) string { return "" }}
	env.Exec = func(ctx context.Context, name string, gitArgs []string, stdout, stderr io.Writer) int {
		if name == "git" && len(gitArgs) == 3 && gitArgs[0] == "commit" {
			b, err := os.ReadFile(gitArgs[2])
			if err != nil {
				t.Error(err)
			}
			sent = string(b)
		}
		return s.exec(ctx, name, gitArgs, stdout, stderr)
	}
	code = Run(context.Background(), append([]string{"git"}, args...), env)
	return code, sent, s.calls
}

// A message from standard input gets the checks of -m, and git reads the same text from a file.
func TestCommitChecksAMessageFromStandardInput(t *testing.T) {
	for _, args := range [][]string{{"commit", "-F", "-"}, {"commit", "-F-"}, {"commit", "--file=-"}, {"commit", "--file", "-"}, {"commit", "-aF", "-"}} {
		if code, _, calls := pipedCommit(t, "Add it\n\n"+creditLine, args...); code != ExitLint || len(calls) != 0 {
			t.Errorf("%q: code %d, calls %q", args, code, calls)
		}
	}
	if code, sent, _ := pipedCommit(t, "Add the thing\n", "commit", "-F", "-"); code != ExitOK || sent != "Add the thing\n" {
		t.Errorf("code %d, git read %q", code, sent)
	}
}

// vcs cannot check a message that it cannot read, so it refuses the commit.
func TestCommitRefusesAMessageFileThatItCannotRead(t *testing.T) {
	s := &gitSim{branch: "feature/x", top: t.TempDir()}
	code, _, errs := gitRun(t, s, "commit", "-F", "no-such-file")
	if code != ExitFail || len(s.calls) != 0 || !strings.Contains(errs, "cannot read the commit message") {
		t.Errorf("code %d, calls %q, errs %s", code, s.calls, errs)
	}
}

// Git reads a relative path from the folder of -C, and so does the check.
func TestCommitReadsTheMessageFileFromTheFolderOfC(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "msg"), []byte("Add it\n\n"+creditLine), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &gitSim{branch: "feature/x", top: t.TempDir()}
	if code, _, errs := gitRun(t, s, "-C", dir, "commit", "-F", "msg"); code != ExitLint || len(s.calls) != 0 {
		t.Errorf("code %d, calls %q, errs %s", code, s.calls, errs)
	}
}

// Git takes the start of a long flag. vcs must read the same text and refuse the same flags.
func TestShortenedLongFlags(t *testing.T) {
	msg, _, found, _ := message([]string{"--me=one", "--mess", "two", "--mes="}, noFile)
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
