package cli

import (
	"context"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

type dispFake struct {
	fake
	got     forge.Dispatch
	runURL  string
	runErr  error
	wf      string
	called  bool
	fileGot string
}

func (f *dispFake) WorkflowDispatchRun(_ context.Context, d forge.Dispatch) (string, error) {
	f.called, f.got = true, d
	return f.runURL, f.runErr
}

func (f *dispFake) WorkflowFile(_ context.Context, file, _ string) ([]byte, error) {
	f.fileGot = file
	return []byte(f.wf), nil
}

const wfWithInputs = "name: deploy\non:\n  workflow_dispatch:\n    inputs:\n      env:\n        required: true\n      dry:\n        type: boolean\n"

func TestCIDispatchRequest(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		runURL string
		want   forge.Dispatch
		out    string
	}{
		{"ref only", []string{"ci", "dispatch", "deploy.yml", "--ref", "main"}, "", forge.Dispatch{File: "deploy.yml", Ref: "main", Inputs: map[string]string{}}, "ok\nthe server gave no run address. Find the run with: vcs ci runs --branch main --limit 1\n"},
		{"inputs", []string{"ci", "dispatch", "deploy.yml", "--ref", "main", "--input", "env=staging", "--input", "dry=true"}, "", forge.Dispatch{File: "deploy.yml", Ref: "main", Inputs: map[string]string{"env": "staging", "dry": "true"}}, "ok\nthe server gave no run address. Find the run with: vcs ci runs --branch main --limit 1\n"},
		{"value holds =", []string{"ci", "dispatch", "deploy.yml", "--ref", "main", "--input", "env=a=b"}, "https://git.example/o/r/actions/runs/4", forge.Dispatch{File: "deploy.yml", Ref: "main", Inputs: map[string]string{"env": "a=b"}}, "ok\nhttps://git.example/o/r/actions/runs/4\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &dispFake{wf: wfWithInputs, runURL: tc.runURL}
			code, out, _ := run(t, f, nil, false, tc.args...)
			if code != ExitOK || out != tc.out {
				t.Fatalf("%d %q", code, out)
			}
			if f.got.File != tc.want.File || f.got.Ref != tc.want.Ref || len(f.got.Inputs) != len(tc.want.Inputs) {
				t.Fatalf("got %+v", f.got)
			}
			for k, v := range tc.want.Inputs {
				if f.got.Inputs[k] != v {
					t.Errorf("input %s = %q", k, f.got.Inputs[k])
				}
			}
		})
	}
}

func TestCIDispatchMissingRoute(t *testing.T) {
	f := &dispFake{runErr: forge.ErrNoDispatchRoute}
	code, _, errOut := run(t, f, nil, false, "ci", "dispatch", "deploy.yml", "--ref", "main")
	if code != ExitFail || !strings.Contains(errOut, "does not offer the workflow dispatch route") {
		t.Errorf("%d %q", code, errOut)
	}
}

func TestCIDispatchUnknownInput(t *testing.T) {
	f := &dispFake{wf: wfWithInputs}
	code, _, errOut := run(t, f, nil, false, "ci", "dispatch", "deploy.yml", "--ref", "main", "--input", "envv=x")
	if code != ExitUsage || f.called || !strings.Contains(errOut, "does not list input envv") || !strings.Contains(errOut, "dry, env") {
		t.Errorf("%d called=%v %q", code, f.called, errOut)
	}
	// A workflow that lists no inputs accepts any name.
	g := &dispFake{wf: "on: workflow_dispatch\n"}
	if code, _, _ := run(t, g, nil, false, "ci", "dispatch", "deploy.yml", "--ref", "main", "--input", "any=1"); code != ExitOK || !g.called {
		t.Errorf("no listed inputs: %d", code)
	}
}

func TestCIDispatchUsage(t *testing.T) {
	for _, a := range [][]string{
		{"ci", "dispatch", "deploy.yml"},
		{"ci", "dispatch", "--ref", "main"},
		{"ci", "dispatch", "deploy.txt", "--ref", "main"},
		{"ci", "dispatch", "deploy.yml", "--ref", "main", "--input", "novalue"},
		{"ci", "dispatch", "deploy.yml", "--ref", "main", "--input", "=x"},
		{"ci", "dispatch", "deploy.yml", "--ref", "main", "--input", "a=1", "--input", "a=2"},
	} {
		if code, _, _ := run(t, &dispFake{}, nil, false, a...); code != ExitUsage {
			t.Errorf("%v: %d", a, code)
		}
	}
	if code, _, _ := run(t, fake{}, nil, false, "ci", "dispatch", "a.yml", "--ref", "main"); code != ExitUnavailable {
		t.Errorf("no driver: %d", code)
	}
	for _, y := range []string{"on: [push]\n", "on: workflow_dispatch\n", "name: x\n"} {
		if _, listed, err := dispatchInputNames([]byte(y)); listed || err != nil {
			t.Errorf("%q: listed=%v err=%v", y, listed, err)
		}
	}
	if _, _, err := dispatchInputNames([]byte("on: [\n")); err == nil {
		t.Errorf("bad yaml gave no error")
	}
}
