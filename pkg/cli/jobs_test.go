package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

const testSHA = "0123456789012345678901234567890123456789"

// ciSim gives one set of runs and jobs for each poll, and repeats the last set.
type ciSim struct {
	fake
	steps []map[forge.Run][]forge.Job
	at    int
	err   error
	slow  time.Duration
}

func (s *ciSim) CIRuns(ctx context.Context, f forge.RunFilter) ([]forge.Run, error) {
	if s.slow > 0 {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if s.err != nil {
		return nil, s.err
	}
	var runs []forge.Run
	if len(s.steps) > 0 {
		for r := range s.steps[min(s.at, len(s.steps)-1)] {
			runs = append(runs, r)
		}
	}
	// Newest first, as a driver gives them.
	if len(runs) == 2 && runs[0].ID < runs[1].ID {
		runs[0], runs[1] = runs[1], runs[0]
	}
	s.at++
	return runs, nil
}

func (s *ciSim) CIJobs(_ context.Context, id int64) ([]forge.Job, error) {
	for r, jobs := range s.steps[min(s.at-1, len(s.steps)-1)] {
		if r.ID == id {
			return jobs, nil
		}
	}
	return nil, nil
}

func watchCI(t *testing.T, c forge.Client, dir string, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	env := Env{
		Stdout: &out, Stderr: &errb, Getenv: func(string) string { return "" }, WatchDir: dir,
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
		Sleep:     func(context.Context, time.Duration) {},
		Now:       func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) },
	}
	code := Run(context.Background(), args, env)
	return code, out.String() + errb.String()
}

func run1(id int64, status string) forge.Run { return forge.Run{ID: id, Status: status} }

func job(id int64, name, status string) forge.Job {
	return forge.Job{ID: id, Name: name, Status: status, Attempt: 1}
}

func TestCIWatchTwoRuns(t *testing.T) {
	sim := &ciSim{steps: []map[forge.Run][]forge.Job{
		{run1(1, "running"): {job(11, "test", "running")}},
		// The second run of the push shows up later.
		{run1(1, "success"): {job(11, "test", "success")}, run1(2, "running"): {job(21, "lint", "waiting")}},
		{run1(1, "success"): {job(11, "test", "success")}, run1(2, "failure"): {job(21, "lint", "failure")}},
	}}
	code, said := watchCI(t, sim, "", "ci", "watch", testSHA)
	want := []string{"run 1 test: running\n", "run 1 test: success\n", "run 2 lint: waiting\n", "run 2 lint: failure  (vcs ci log 21 --tail 80)\n", "RESULT: a run did not pass"}
	if code != ExitFail {
		t.Fatalf("%d %q", code, said)
	}
	for _, w := range want {
		if strings.Count(said, w) != 1 {
			t.Errorf("%q is not in the output one time: %q", w, said)
		}
	}
}

func TestCIWatchEnds(t *testing.T) {
	green := &ciSim{steps: []map[forge.Run][]forge.Job{{run1(1, "success"): {job(11, "test", "success")}}}}
	if code, said := watchCI(t, green, "", "ci", "watch", testSHA); code != ExitOK || !strings.Contains(said, "every run passed") {
		t.Errorf("green: %d %q", code, said)
	}
	if code, said := watchCI(t, &ciSim{}, "", "ci", "watch", testSHA); code != ExitTimeout || !strings.Contains(said, "no run started for 0123456") {
		t.Errorf("no run: %d %q", code, said)
	}
	slow := &ciSim{steps: []map[forge.Run][]forge.Job{{run1(1, "running"): nil}}}
	if code, said := watchCI(t, slow, "", "ci", "watch", testSHA, "--timeout", "60"); code != ExitTimeout || !strings.Contains(said, "timeout after 60s") {
		t.Errorf("timeout: %d %q", code, said)
	}
	noJobs := &ciSim{err: forge.ErrUnsupported}
	if code, said := watchCI(t, noJobs, "", "ci", "watch", testSHA); code != ExitUnavailable || !strings.Contains(said, "cannot list the jobs") {
		t.Errorf("unsupported: %d %q", code, said)
	}
	if code, said := watchCI(t, green, "", "ci", "watch", "nothing"); code != ExitFail || !strings.Contains(said, "no commit for") {
		t.Errorf("bad ref: %d %q", code, said)
	}
}

func TestRedRunToldOnce(t *testing.T) {
	dir := t.TempDir()
	at := Env{WatchDir: dir, Now: func() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) }}
	rememberPush(at, pushed{Host: "git.example", Repo: "o/r", Ref: "feature/x", SHA: testSHA})
	sim := &ciSim{steps: []map[forge.Run][]forge.Job{
		{run1(7, "running"): nil},
		{run1(7, "failure"): nil, run1(8, "running"): nil},
		{run1(7, "failure"): nil, run1(8, "success"): nil},
	}}
	const line = "red: run 7 of feature/x on git.example/o/r. See vcs ci jobs 7"
	said := []string{}
	for range 4 {
		_, s := watchCI(t, sim, dir, "ci", "runs")
		said = append(said, s)
	}
	if strings.Contains(said[0], "red:") || !strings.Contains(said[1], line) || strings.Contains(said[2]+said[3], "red:") {
		t.Errorf("%q", said)
	}
	if left := readPending(at); len(left) != 0 {
		t.Errorf("a finished push stays: %v", left)
	}
}

func TestRedCheckNeverBreaksACommand(t *testing.T) {
	old := pendingWait
	pendingWait = 20 * time.Millisecond
	defer func() { pendingWait = old }()
	for name, sim := range map[string]*ciSim{"a fault": {err: errors.New("boom")}, "a delay": {slow: time.Second}} {
		dir := t.TempDir()
		env := Env{WatchDir: dir}
		rememberPush(env, pushed{Host: "git.example", Repo: "o/r", Ref: "x", SHA: testSHA})
		var out, errb bytes.Buffer
		env.Stdout, env.Stderr, env.Getenv = &out, &errb, func(string) string { return "" }
		env.NewClient = func(string, string) (forge.Client, error) { return sim, nil }
		tellRed(context.Background(), env, []string{"pr", "status"})
		if out.Len()+errb.Len() != 0 || len(readPending(env)) != 1 {
			t.Errorf("%s: %q %q %v", name, out.String(), errb.String(), readPending(env))
		}
	}
}

func TestRedCheckStaysQuiet(t *testing.T) {
	env := Env{WatchDir: t.TempDir(), Getenv: func(k string) string { return map[string]string{}[k] }}
	for _, args := range [][]string{{"help"}, {"hooks", "run"}, {"ci", "watch"}, {"pr", "watch", "1"}, {}} {
		if !quiet(env, args) {
			t.Errorf("%v is not quiet", args)
		}
	}
	env.Getenv = func(k string) string { return map[string]string{"CI": "true"}[k] }
	if !quiet(env, []string{"pr", "status"}) {
		t.Error("CI is not quiet")
	}
}

func TestPushIsRemembered(t *testing.T) {
	dir := t.TempDir()
	s := &gitSim{branch: "feature/x", top: t.TempDir(), remote: "https://git.example/o/r.git"}
	var out, errb bytes.Buffer
	env := Env{Stdout: &out, Stderr: &errb, Getenv: func(string) string { return "" }, Exec: s.exec, WatchDir: dir}
	g := gitRunner{ctx: context.Background(), env: env}
	g.watchHint([]string{"origin", "feature/x"})
	if !strings.Contains(errb.String(), "watch: vcs ci watch feature/x") {
		t.Errorf("reminder: %q", errb.String())
	}
}
