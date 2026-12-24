package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/timer"
)

// stopFake is a driver with a real stopwatch.
type stopFake struct {
	timeFake
	calls *[]string
}

func (f stopFake) StopwatchStart(_ context.Context, n int) error { return f.call("start", n) }
func (f stopFake) StopwatchStop(_ context.Context, n int) error  { return f.call("stop", n) }
func (f stopFake) StopwatchCancel(_ context.Context, n int) error {
	return f.call("cancel", n)
}
func (f stopFake) call(name string, n int) error {
	*f.calls = append(*f.calls, fmt.Sprintf("%s %d", name, n))
	return f.err
}

// stopwatchRun runs one command with a config directory and a fixed clock.
func stopwatchRun(c forge.Client, dir string, at time.Time, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	e := Env{
		Stdout: &out, Stderr: &errb, IsTerminal: true, ConfigDir: dir,
		Getenv:    func(string) string { return "" },
		Now:       func() time.Time { return at },
		RemoteURL: func() (string, error) { return "https://github.com/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
	}
	code := Run(context.Background(), args, e)
	return code, out.String(), errb.String()
}

func TestStopwatchOnTheForge(t *testing.T) {
	var calls []string
	c := stopFake{calls: &calls}
	dir := t.TempDir()
	for verb, want := range map[string]string{"start": "started\t4\tforge\n", "stop": "stopped\t4\tforge\n", "cancel": "cancelled\t4\tforge\n"} {
		if code, out, _ := stopwatchRun(c, dir, time.Now(), "stopwatch", verb, "4"); code != ExitOK || out != want {
			t.Errorf("%s: %d %q", verb, code, out)
		}
	}
	if len(calls) != 3 {
		t.Errorf("calls: %v", calls)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("a forge timer wrote on the machine: %v", files)
	}
	c.err = forge.ErrNotFound
	if code, out, _ := stopwatchRun(c, dir, time.Now(), "stopwatch", "stop", "4"); code != ExitFail || out != "" {
		t.Errorf("failed call: %d %q", code, out)
	}
}

func TestStopwatchOnTheMachine(t *testing.T) {
	c := fake{} // a driver with no time tracking, as for GitHub
	dir := t.TempDir()
	t0 := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	code, out, errb := stopwatchRun(c, dir, t0, "stopwatch", "start", "4")
	if code != ExitOK || out != "started\t4\tlocal\n" || !strings.Contains(errb, "Others cannot see it") {
		t.Fatalf("start: %d %q %q", code, out, errb)
	}
	if code, _, _ := stopwatchRun(c, dir, t0, "stopwatch", "start", "4"); code != ExitFail {
		t.Errorf("second start: %d", code)
	}
	code, out, _ = stopwatchRun(c, dir, t0.Add(time.Minute), "stopwatch", "list", "--check")
	if code != ExitFound || out != "o/r\t4\t60\t2026-01-02T03:00:00Z\tlocal:github.com\n" {
		t.Errorf("list: %d %q", code, out)
	}
	code, out, errb = stopwatchRun(c, dir, t0.Add(21*time.Minute), "stopwatch", "stop", "4")
	if code != ExitOK || out != "stopped\t4\tlocal\t1260\t0h21m0s\n" || !strings.Contains(errb, timer.FileName) {
		t.Errorf("stop: %d %q %q", code, out, errb)
	}
	if raw, err := os.ReadFile(timer.Store{Dir: dir}.Path()); err != nil || !strings.Contains(string(raw), `"seconds": 1260`) {
		t.Errorf("record: %q %v", raw, err)
	}
	for _, verb := range []string{"stop", "cancel"} {
		if code, _, errb := stopwatchRun(c, dir, t0, "stopwatch", verb, "4"); code != ExitFail || !strings.Contains(errb, "no timer runs") {
			t.Errorf("%s with no timer: %d %q", verb, code, errb)
		}
	}
	stopwatchRun(c, dir, t0, "stopwatch", "start", "5")
	if code, out, _ := stopwatchRun(c, dir, t0, "stopwatch", "cancel", "5"); code != ExitOK || out != "cancelled\t5\tlocal\n" {
		t.Errorf("cancel: %d %q", code, out)
	}
	if code, out, _ := stopwatchRun(c, dir, t0, "stopwatch", "list", "--check"); code != ExitOK || out != "" {
		t.Errorf("list none: %d %q", code, out)
	}
}

// A forge that holds time entries and has no stopwatch gets the duration at the stop.
func TestStopwatchLogsALocalTimer(t *testing.T) {
	var added string
	c := timeFake{added: &added}
	dir := t.TempDir()
	t0 := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	stopwatchRun(c, dir, t0, "stopwatch", "start", "4")
	code, out, _ := stopwatchRun(c, dir, t0.Add(time.Hour), "stopwatch", "stop", "4")
	if code != ExitOK || out != "stopped\t4\tforge\t3600\t1h0m0s\n" || added != "4/3600" {
		t.Errorf("stop: %d %q %q", code, out, added)
	}
}

func TestStopwatchArguments(t *testing.T) {
	for _, verb := range []string{"start", "stop", "cancel"} {
		for _, a := range [][]string{{}, {"x"}, {"0"}, {"1", "2"}} {
			args := append([]string{"stopwatch", verb}, a...)
			if code, _, _ := stopwatchRun(fake{}, t.TempDir(), time.Now(), args...); code != ExitUsage {
				t.Errorf("%v: %d", args, code)
			}
		}
	}
}

func TestStopwatchRecords(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	// The verb must work with no remote and no driver.
	records := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		e := Env{
			Stdout: &out, Stderr: &errb, IsTerminal: true, ConfigDir: dir,
			Getenv:    func(string) string { return "" },
			RemoteURL: func() (string, error) { return "", fmt.Errorf("no remote") },
			NewClient: func(string, string) (forge.Client, error) {
				t.Error("records made a client")
				return fake{}, nil
			},
		}
		code := Run(context.Background(), append([]string{"stopwatch", "records"}, args...), e)
		return code, out.String(), errb.String()
	}
	if code, out, _ := records(); code != ExitOK || out != "" {
		t.Errorf("no record: %d %q", code, out)
	}
	stopwatchRun(fake{}, dir, t0, "stopwatch", "start", "4")
	stopwatchRun(fake{}, dir, t0.Add(21*time.Minute), "stopwatch", "stop", "4")
	stopwatchRun(fake{}, dir, t0, "stopwatch", "start", "5")
	want := "o/r\t4\t1260\t0h21m0s\t2026-01-02T03:00:00Z\t2026-01-02T03:21:00Z\tlocal:github.com\n"
	if code, out, errb := records(); code != ExitOK || out != want {
		t.Errorf("records: %d %q %q", code, out, errb)
	}
	if code, _, _ := records("4"); code != ExitUsage {
		t.Errorf("with a number: %d", code)
	}
	if err := os.WriteFile(timer.Store{Dir: dir}.Path(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errb := records(); code != ExitFail || out != "" || !strings.Contains(errb, "damaged") {
		t.Errorf("damaged: %d %q %q", code, out, errb)
	}
}
