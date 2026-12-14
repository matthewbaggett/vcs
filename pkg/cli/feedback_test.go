package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// fbFake is a forge driver that holds feedback rows. It answers each call from fixed data.
type fbFake struct {
	fake
	login   string
	scoped  []int
	rows    map[int][]forge.FeedbackRow
	err     error
	scopeIn *[]string // the arguments of each FeedbackPRs call
}

func (f fbFake) CurrentUser(context.Context) (string, error) { return f.login, f.err }

func (f fbFake) FeedbackPRs(_ context.Context, login string, all bool) ([]int, error) {
	if f.scopeIn != nil {
		*f.scopeIn = append(*f.scopeIn, fmt.Sprintf("%s/%v", login, all))
	}
	return f.scoped, f.err
}

func (f fbFake) Feedback(_ context.Context, n int) ([]forge.FeedbackRow, error) {
	return f.rows[n], f.err
}

// noFeedback is a driver without the optional feedback interface.
type noFeedback struct{ fake }

type fbRepo struct {
	t   *testing.T
	dir string
}

func newFBRepo(t *testing.T) *fbRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_COMMON_DIR"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return &fbRepo{t: t, dir: dir}
}

// run runs `vcs pr feedback ...` in the repo with a driver. A nil driver means the build has none.
func (r *fbRepo) run(c forge.Client, stdin string, args ...string) (int, string, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	env := Env{
		Stdout: &out, Stderr: &errOut, Stdin: strings.NewReader(stdin), Getenv: os.Getenv,
		RemoteURL: func() (string, error) { return "https://git.example.com/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
		Exec: func(ctx context.Context, name string, a []string, stdout, stderr io.Writer) int {
			cmd := exec.CommandContext(ctx, name, a...)
			cmd.Dir, cmd.Stdout, cmd.Stderr = r.dir, stdout, stderr
			if err := cmd.Run(); err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					return ee.ExitCode()
				}
				return 1
			}
			return 0
		},
	}
	code := Run(context.Background(), append([]string{"pr", "feedback"}, args...), env)
	return code, out.String(), errOut.String()
}

var feedbackRows = map[int][]forge.FeedbackRow{
	5: {
		{PR: 5, Kind: "comment", ID: 1, User: "maria", Created: "2026-11-24T10:00:00Z", State: "-", Location: "-", Body: "Two\nlines\tand a tab and a \\ slash"},
		{PR: 5, Kind: "comment", ID: 2, User: "me", Created: "2026-11-24T10:01:00Z", State: "-", Location: "-", Body: "My own text"},
		{PR: 5, Kind: "comment", ID: 3, User: "bot", Created: "2026-11-24T10:02:00Z", State: "-", Location: "-", Body: "⏳ claim by a worker"},
		{PR: 5, Kind: "comment", ID: 4, User: "bot", Created: "2026-11-24T10:03:00Z", State: "-", Location: "-", Body: "patrol: parked for now"},
		{PR: 5, Kind: "comment", ID: 5, User: "bot", Created: "2026-11-24T10:04:00Z", State: "-", Location: "-", Body: "feedback-fetcher: ran"},
		{PR: 5, Kind: "review", ID: 6, User: "ben", Created: "2026-11-24T11:00:00Z", State: "changes_requested", Location: "-", Body: "Fix it."},
		{PR: 5, Kind: "inline", ID: 7, User: "ben", Created: "2026-11-24T11:01:00Z", State: "-", Location: "a.go:4", Body: "Rename.", Thread: "PRRT_9", Resolved: "false"},
	},
	6: {
		{PR: 6, Kind: "comment", ID: 1, User: "dana", Created: "2026-11-25T10:00:00Z", State: "-", Location: "-", Body: "Hello"},
	},
}

func TestFeedbackListHidesOwnTextAndEscapesTheBody(t *testing.T) {
	r := newFBRepo(t)
	code, out, errOut := r.run(fbFake{login: "me", rows: feedbackRows}, "", "list", "--pr", "5")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	want := []string{
		"5\tcomment\t1\tmaria\t2026-11-24T10:00:00Z\t-\t-\tTwo\\nlines\\tand a tab and a \\\\ slash\t-\t-",
		"5\treview\t6\tben\t2026-11-24T11:00:00Z\tchanges_requested\t-\tFix it.\t-\t-",
		"5\tinline\t7\tben\t2026-11-24T11:01:00Z\t-\ta.go:4\tRename.\tPRRT_9\tfalse",
	}
	if got := strings.Split(strings.TrimSuffix(out, "\n"), "\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("rows differ\n got  %q\n want %q", got, want)
	}
}

func TestFeedbackListIncludeSelfKeepsEverything(t *testing.T) {
	r := newFBRepo(t)
	code, out, _ := r.run(fbFake{login: "me", rows: feedbackRows}, "", "list", "--pr", "5", "--include-self")
	if code != ExitOK || strings.Count(out, "\n") != 7 {
		t.Fatalf("exit %d, %d rows, want 7\n%s", code, strings.Count(out, "\n"), out)
	}
}

func TestFeedbackListTakesRepeatedPRFlagsInOrder(t *testing.T) {
	r := newFBRepo(t)
	var scope []string
	code, out, _ := r.run(fbFake{login: "me", rows: feedbackRows, scopeIn: &scope}, "", "list", "--pr", "6", "--pr=5")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if len(scope) != 0 {
		t.Errorf("--pr names the pull requests, so the scope call must not run: %v", scope)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "6\t") || !strings.HasPrefix(lines[1], "5\t") {
		t.Errorf("pull request 6 comes first, then 5:\n%s", out)
	}
}

func TestFeedbackListChoosesThePullRequestsByScope(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"my own", []string{"list"}, "me/false"},
		{"another author", []string{"list", "--author", "dana"}, "dana/false"},
		{"every author", []string{"list", "--all-authors"}, "me/true"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newFBRepo(t)
			var scope []string
			code, out, errOut := r.run(fbFake{login: "me", scoped: []int{6}, rows: feedbackRows, scopeIn: &scope}, "", c.args...)
			if code != ExitOK || !reflect.DeepEqual(scope, []string{c.want}) {
				t.Fatalf("exit %d, scope %v, want %s\n%s", code, scope, c.want, errOut)
			}
			if !strings.HasPrefix(out, "6\tcomment\t1\tdana\t") {
				t.Errorf("rows of pull request 6 expected:\n%s", out)
			}
		})
	}
}

func TestFeedbackListEmptyIsNotAnError(t *testing.T) {
	r := newFBRepo(t)
	code, out, _ := r.run(fbFake{login: "me"}, "", "list")
	if code != ExitOK || out != "" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestFeedbackSeenRecordsRowsAndNewHidesThem(t *testing.T) {
	r := newFBRepo(t)
	c := fbFake{login: "me", rows: feedbackRows}
	_, rows, _ := r.run(c, "", "list", "--pr", "5")
	// Record the first two rows twice. A row that is there already is not added again.
	first := strings.Join(strings.Split(rows, "\n")[:2], "\n") + "\n"
	for i := 0; i < 2; i++ {
		if code, _, errOut := r.run(c, first, "seen"); code != ExitOK {
			t.Fatalf("seen exit %d\n%s", code, errOut)
		}
	}
	rec, err := os.ReadFile(filepath.Join(r.dir, ".git", "feedback-seen.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "o/r\t5\tcomment\t1\no/r\t5\treview\t6\n"; string(rec) != want {
		t.Errorf("record %q, want %q", rec, want)
	}
	_, fresh, _ := r.run(c, "", "list", "--pr", "5", "--new")
	if got := strings.Count(fresh, "\n"); got != 1 || !strings.Contains(fresh, "\tinline\t7\t") {
		t.Errorf("--new must leave only the inline row:\n%s", fresh)
	}
	_, all, _ := r.run(c, "", "list", "--pr", "5")
	if strings.Count(all, "\n") != 3 {
		t.Errorf("without --new the list keeps every row:\n%s", all)
	}
}

func TestFeedbackSeenCreatesTheRecordAndSkipsBadRows(t *testing.T) {
	r := newFBRepo(t)
	if code, _, _ := r.run(nil, "5\tcomment\t\tx\n\njunk\n", "seen"); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	rec, err := os.ReadFile(filepath.Join(r.dir, ".git", "feedback-seen.tsv"))
	if err != nil || len(rec) != 0 {
		t.Errorf("the record must exist and stay empty: %q, %v", rec, err)
	}
}

func TestFeedbackUsageErrorsExit64(t *testing.T) {
	r := newFBRepo(t)
	c := fbFake{login: "me", rows: feedbackRows}
	for _, args := range [][]string{
		{"list", "--pr", "x"},
		{"list", "--pr", "0"},
		{"list", "extra"},
		{"seen", "extra"},
		{"list", "--bogus"},
		{"list", "--pr"},
	} {
		if code, _, _ := r.run(c, "", args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
	t.Run("not a git checkout", func(t *testing.T) {
		outside := &fbRepo{t: t, dir: t.TempDir()}
		if code, _, _ := outside.run(c, "", "list", "--pr", "5"); code != ExitUsage {
			t.Errorf("exit %d, want %d", code, ExitUsage)
		}
		if code, _, _ := outside.run(c, "", "seen"); code != ExitUsage {
			t.Errorf("seen: exit %d, want %d", code, ExitUsage)
		}
	})
}

func TestFeedbackNeedsAHomeRemote(t *testing.T) {
	var out, errOut bytes.Buffer
	env := Env{Stdout: &out, Stderr: &errOut, Getenv: os.Getenv, RemoteURL: func() (string, error) { return "", errors.New("no origin") }}
	if code := Run(context.Background(), []string{"pr", "feedback", "list"}, env); code != ExitUsage {
		t.Errorf("exit %d, want %d\n%s", code, ExitUsage, errOut.String())
	}
}

func TestFeedbackCallFailureExits1(t *testing.T) {
	r := newFBRepo(t)
	if code, _, _ := r.run(fbFake{login: "me", err: errors.New("down")}, "", "list", "--pr", "5"); code != ExitFail {
		t.Errorf("exit %d, want %d", code, ExitFail)
	}
}

func TestFeedbackOnAHostWithoutSupportExits69(t *testing.T) {
	r := newFBRepo(t)
	if code, _, _ := r.run(noFeedback{}, "", "list", "--pr", "5"); code != ExitUnavailable {
		t.Errorf("exit %d, want %d", code, ExitUnavailable)
	}
}
