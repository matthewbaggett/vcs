package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

type graphFake struct {
	fake
	g   forge.RunGraph
	err error
}

func (f *graphFake) CIRunGraph(context.Context, int64) (forge.RunGraph, error) { return f.g, f.err }

func at(s int) time.Time {
	return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC).Add(time.Duration(s) * time.Second)
}

func sample() forge.RunGraph {
	return forge.RunGraph{
		ID: 331, Workflow: "ci.yml", Status: "failure", Ref: "#12", Title: "Add the\x1b[2J retry", Started: at(0), Stopped: at(180),
		Jobs: []forge.GraphJob{
			{ID: 1, Name: "changes", Status: "success", Started: at(0), Stopped: at(30)},
			{ID: 2, Name: "lint", Status: "success", Needs: []int64{1}, Started: at(30), Stopped: at(75)},
			{ID: 3, Name: "test", Status: "failure", Needs: []int64{1}, Started: at(30), Stopped: at(180)},
			{ID: 4, Name: "publish", Status: "skipped", Needs: []int64{2, 3}},
			{ID: 5, Name: "call", Status: "success", Wrapper: true},
			{ID: 6, Name: "later", Status: "waiting", Needs: []int64{3}},
		},
	}
}

func graph(t *testing.T, c forge.Client, width int, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	e := Env{
		Stdout: &out, Stderr: &errb, Getenv: func(k string) string { return env[k] },
		TermWidth: func() int { return width },
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
		Now:       func() time.Time { return at(240) },
	}
	code := Run(context.Background(), append([]string{"ci", "graph"}, args...), e)
	return code, out.String(), errb.String()
}

func TestCIGraphPipedRows(t *testing.T) {
	code, out, _ := graph(t, &graphFake{g: sample()}, 0, nil, "331")
	want := "3\ttest\tfailure\t30\t150\t1\t331\n4\tpublish\tskipped\t\t\t2,3\t331\n"
	if code != ExitOK || !strings.Contains(out, want) || strings.Contains(out, "\x1b") {
		t.Errorf("code %d, out:\n%s", code, out)
	}
}

func TestCIGraphDraws(t *testing.T) {
	_, out, _ := graph(t, &graphFake{g: sample()}, 0, nil, "331", "--draw")
	for _, want := range []string{"✔ changes", "├─✔ lint", "└─✖ test", "└─○ later", "⊘ skipped: publish", "✖ test: vcs ci log 3 --tail 80", "wall 3m00s", "2m30s", "█", "▒"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") || strings.Contains(out, "call") {
		t.Errorf("control text or a wrapper in:\n%s", out)
	}
}

func TestCIGraphColourAndWidth(t *testing.T) {
	_, out, _ := graph(t, &graphFake{g: sample()}, 120, nil, "331")
	if !strings.Contains(out, "\x1b[31m") {
		t.Errorf("no colour:\n%q", out)
	}
	_, out, _ = graph(t, &graphFake{g: sample()}, 50, map[string]string{"NO_COLOR": "1"}, "331")
	if strings.Contains(out, "\x1b") {
		t.Errorf("colour with NO_COLOR:\n%q", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, "vcs ci log") && utf8.RuneCountInString(l) > 52 {
			t.Errorf("too wide: %q", l)
		}
	}
}

func TestCIGraphRunning(t *testing.T) {
	g := sample()
	g.Status, g.Stopped, g.Notes = "running", time.Time{}, []string{"a gap"}
	g.Jobs[2].Status, g.Jobs[2].Stopped = "running", time.Time{}
	_, out, errText := graph(t, &graphFake{g: g}, 100, map[string]string{"TERM": "dumb"}, "331")
	if !strings.Contains(out, "wall 4m00s") || !strings.Contains(out, "3m30s") || !strings.Contains(errText, "a gap") {
		t.Errorf("out:\n%s%s", out, errText)
	}
}

func TestCIGraphFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		c    forge.Client
		args []string
		want int
	}{
		"no grapher":  {&fake{}, []string{"331"}, ExitUnavailable},
		"unsupported": {&graphFake{err: forge.ErrUnsupported}, []string{"331"}, ExitUnavailable},
		"read fails":  {&graphFake{err: errors.New("boom")}, []string{"331"}, ExitFail},
		"two targets": {&graphFake{}, []string{"331", "--branch", "x"}, ExitUsage},
		"bad number":  {&graphFake{}, []string{"--branch", "#x"}, ExitUsage},
	} {
		if code, _, _ := graph(t, tc.c, 0, nil, tc.args...); code != tc.want {
			t.Errorf("%s: code %d, want %d", name, code, tc.want)
		}
	}
}

func TestGroupSkipped(t *testing.T) {
	got := group([]string{"Ship", "Cancel the run after Test fails", "Cancel the run after Lint fails", "Cancel the run after Build fails"})
	if len(got) != 2 || got[1] != "3 × 'Cancel the run after … fails'" && !strings.HasPrefix(got[1], "3 × 'Cancel the run after ") {
		t.Errorf("group = %q", got)
	}
}

// branchFake holds the runs of a branch head, and remembers which runs the command drew.
type branchFake struct {
	graphFake
	runs  []forge.Run
	drawn []int64
	sha   string
}

func (f *branchFake) CIRuns(_ context.Context, filter forge.RunFilter) ([]forge.Run, error) {
	f.sha = filter.SHA
	return f.runs, f.err
}

func (f *branchFake) CIRunGraph(_ context.Context, id int64) (forge.RunGraph, error) {
	f.drawn = append(f.drawn, id)
	g := sample()
	g.ID = id
	return g, nil
}

func (f *branchFake) PRStatus(context.Context, int) (forge.PRStatus, error) {
	return forge.PRStatus{HeadSHA: "abc123def456"}, nil
}

func TestCIGraphBranch(t *testing.T) {
	runs := []forge.Run{{ID: 9, Workflow: "site.yml"}, {ID: 8, Workflow: "ci.yml"}, {ID: 5, Workflow: "ci.yml"}}
	git := func(_ context.Context, _ string, args []string, stdout, _ io.Writer) int {
		if args[1] == "--abbrev-ref" {
			_, _ = io.WriteString(stdout, "feature/x\n")
			return 0
		}
		if !strings.Contains(args[len(args)-1], "feature/x") {
			return 1
		}
		_, _ = io.WriteString(stdout, testSHA+"\n")
		return 0
	}
	for name, tc := range map[string]struct {
		args []string
		runs []forge.Run
		sha  string
		code int
		want []int64
	}{
		"current branch": {nil, runs, testSHA, ExitOK, []int64{8, 9}},
		"named branch":   {[]string{"--branch", "feature/x"}, runs, testSHA, ExitOK, []int64{8, 9}},
		"pull request":   {[]string{"--branch", "#12"}, runs, "abc123def456", ExitOK, []int64{8, 9}},
		"no such branch": {[]string{"--branch", "gone"}, runs, "", ExitFail, nil},
		"no run":         {nil, nil, testSHA, ExitFail, nil},
	} {
		f := &branchFake{runs: tc.runs}
		var out, errb bytes.Buffer
		env := Env{
			Stdout: &out, Stderr: &errb, Getenv: func(string) string { return "" }, Exec: git,
			RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
			NewClient: func(string, string) (forge.Client, error) { return f, nil },
		}
		code := Run(context.Background(), append([]string{"ci", "graph", "--draw"}, tc.args...), env)
		if code != tc.code || f.sha != tc.sha || !slices.Equal(f.drawn, tc.want) {
			t.Errorf("%s: code %d, sha %q, drawn %v: %s", name, code, f.sha, f.drawn, errb.String())
		}
		if len(tc.want) == 2 && !strings.Contains(out.String(), "waiting\n\nci.yml  run 9") {
			t.Errorf("%s: two graphs:\n%s", name, out.String())
		}
	}
}
