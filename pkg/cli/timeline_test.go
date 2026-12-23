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

// timelineFake serves one run through the reader that ci jobs and ci graph share.
type timelineFake struct {
	fake
	detail  forge.RunDetail
	rows    []forge.Job
	times   map[int64]forge.JobTime
	flow    string
	err     error // of RunDetail
	timeErr error
	jobsErr error
}

func (f *timelineFake) RunDetail(context.Context, int64) (forge.RunDetail, error) {
	return f.detail, f.err
}

func (f *timelineFake) JobTimes(context.Context, int64) (map[int64]forge.JobTime, error) {
	return f.times, f.timeErr
}

func (f *timelineFake) CIJobs(context.Context, int64) ([]forge.Job, error) { return f.rows, f.jobsErr }

func (f *timelineFake) WorkflowFile(context.Context, string, string) ([]byte, error) {
	return []byte(f.flow), nil
}

func (f *timelineFake) WorkflowDispatchRun(context.Context, forge.Dispatch) (string, error) {
	return "", nil
}

func at(s int) time.Time {
	return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC).Add(time.Duration(s) * time.Second)
}

const timelineFlow = `
jobs:
  changes: {}
  lint: {needs: changes}
  test: {needs: changes}
  publish: {needs: [lint, test]}
  call: {needs: changes}
  later: {needs: test}
  after: {needs: call}
`

func sample() *timelineFake {
	j := func(id int64, name, status string) forge.Job { return forge.Job{ID: id, Name: name, Status: status} }
	wrapper := j(5, "call", "success")
	wrapper.NoLog = true
	span := func(from, to int) forge.JobTime { return forge.JobTime{Started: at(from), Stopped: at(to)} }
	return &timelineFake{
		detail: forge.RunDetail{Workflow: ".forgejo/workflows/ci.yml", Status: "failure", Ref: "#12", Title: "Add the\x1b[2J retry", Started: at(0), Stopped: at(180)},
		rows: []forge.Job{
			j(1, "changes", "success"), j(2, "lint", "success"), j(3, "test", "failure"), j(4, "publish", "skipped"),
			wrapper, j(6, "later", "waiting"), j(7, "call-1", "success"), j(8, "after", "waiting"),
		},
		times: map[int64]forge.JobTime{1: span(0, 30), 2: span(30, 75), 3: span(30, 180), 7: span(30, 40)},
		flow:  timelineFlow,
	}
}

func graph(t *testing.T, c forge.Client, width int, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	e := Env{
		Stdout: &out, Stderr: &errb, Getenv: func(k string) string { return env[k] },
		Width:      func() int { return width },
		IsTerminal: width > 0,
		RemoteURL:  func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient:  func(string, string) (forge.Client, error) { return c, nil },
		Now:        func() time.Time { return at(240) },
	}
	code := Run(context.Background(), append([]string{"ci", "graph"}, args...), e)
	return code, out.String(), errb.String()
}

func TestCIGraphPipedRows(t *testing.T) {
	code, out, _ := graph(t, sample(), 0, nil, "331")
	// The job after the wrapper needs the job that the wrapper calls, which takes its needs.
	want := "3\ttest\tfailure\t30\t150\t1\t331\n4\tpublish\tskipped\t\t\t2,3\t331\n"
	if code != ExitOK || !strings.Contains(out, want) || !strings.Contains(out, "7\tcall-1\tsuccess\t30\t10\t1\t331") ||
		!strings.Contains(out, "8\tafter\twaiting\t\t\t7\t331") || strings.Contains(out, "\x1b") {
		t.Errorf("code %d, out:\n%s", code, out)
	}
}

func TestCIGraphDraws(t *testing.T) {
	_, out, _ := graph(t, sample(), 0, nil, "331", "--draw")
	for _, want := range []string{"✓ changes", "├─✓ lint", "─✗ test", "└─○ later", "⊘ skipped: publish", "✗ test: vcs ci log 3 --tail 80", "wall 3m00s", "2m30s", "█", "▒"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") || strings.Contains(out, "✓ call ") {
		t.Errorf("control text or a wrapper in:\n%s", out)
	}
}

func TestCIGraphColourAndWidth(t *testing.T) {
	_, out, _ := graph(t, sample(), 120, nil, "331")
	if !strings.Contains(out, "\x1b[31m") {
		t.Errorf("no colour:\n%q", out)
	}
	_, out, _ = graph(t, sample(), 50, map[string]string{"NO_COLOR": "1"}, "331")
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
	f := sample()
	f.detail.Status, f.detail.Stopped = "running", time.Time{}
	f.rows[2].Status = "running"
	f.times[3] = forge.JobTime{Started: at(30)}
	delete(f.times, 2) // an old task
	_, out, errText := graph(t, f, 100, map[string]string{"TERM": "dumb"}, "331")
	if !strings.Contains(out, "wall 4m00s") || !strings.Contains(out, "3m30s") || !strings.Contains(errText, "no times for 1 finished jobs") {
		t.Errorf("out:\n%s%s", out, errText)
	}
}

func TestCIGraphGaps(t *testing.T) {
	f := sample()
	f.flow, f.timeErr = "not: [a workflow", errors.New("boom")
	code, _, errText := graph(t, f, 0, nil, "331")
	if code != ExitOK || !strings.Contains(errText, "needs are missing") || !strings.Contains(errText, "times were not read: boom") {
		t.Errorf("code %d: %s", code, errText)
	}
}

// An agent at a terminal gets the rows, as it does from ci jobs.
func TestCIGraphAgent(t *testing.T) {
	_, out, _ := graph(t, sample(), 100, map[string]string{"CLAUDECODE": "1"}, "331")
	if !strings.HasPrefix(out, "1\tchanges\t") {
		t.Errorf("out:\n%s", out)
	}
}

func TestCIGraphFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		c    forge.Client
		args []string
		want int
	}{
		"no describer": {&fake{}, []string{"331"}, ExitUnavailable},
		"unsupported":  {&timelineFake{err: forge.ErrUnsupported}, []string{"331"}, ExitUnavailable},
		"read fails":   {&timelineFake{err: errors.New("boom")}, []string{"331"}, ExitFail},
		"jobs fail":    {&timelineFake{jobsErr: errors.New("boom")}, []string{"331"}, ExitFail},
		"two targets":  {sample(), []string{"331", "--branch", "x"}, ExitUsage},
		"bad number":   {sample(), []string{"--branch", "#x"}, ExitUsage},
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
	timelineFake
	runs  []forge.Run
	drawn []int64
	sha   string
}

func (f *branchFake) CIRuns(_ context.Context, filter forge.RunFilter) ([]forge.Run, error) {
	f.sha = filter.SHA
	return f.runs, f.err
}

func (f *branchFake) CIJobs(_ context.Context, id int64) ([]forge.Job, error) {
	f.drawn = append(f.drawn, id)
	return f.rows, nil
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
		f := &branchFake{timelineFake: *sample(), runs: tc.runs}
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
