package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
	"git.grey.ooo/packages/vcs/pkg/forge/github"
)

const graphFlow = `
jobs:
  lint:
    runs-on: x
  vet:
    name: Vet the code
    runs-on: x
  test:
    needs: [lint, vet]
    strategy: {matrix: {go: [a, b]}}
  docs:
    needs: lint
  ship:
    needs: [test, docs]
`

func graphJobs() []forge.Job {
	j := func(id int64, name, status string) forge.Job { return forge.Job{ID: id, Name: name, Status: status} }
	return []forge.Job{
		j(1, "lint", "success"), j(2, "Vet the code", "success"), j(3, "test (a)", "failure"),
		j(4, "test (b)", "running"), j(5, "docs", "skipped"), j(6, "ship", "waiting"),
	}
}

func TestDrawGraph(t *testing.T) {
	nodes, linked := linkJobs(graphJobs(), []byte(graphFlow))
	if !linked || len(nodes[2].Needs) != 2 || len(nodes[5].Needs) != 3 {
		t.Fatalf("links: %v %+v", linked, nodes)
	}
	got := strings.Join(drawGraph(nodes, false, 80), "\n")
	// Every job has one node line, and each job stands below the jobs that it waits on.
	for _, name := range []string{"lint", "Vet the code", "test (a)", "test (b)", "docs", "ship"} {
		if strings.Count(got, name) != 1 {
			t.Errorf("%s: %s", name, got)
		}
	}
	if strings.Index(got, "ship") < strings.Index(got, "docs") || strings.Contains(got, "\x1b") {
		t.Errorf("order or colour: %q", got)
	}
}

// A chain and a diamond have one right shape.
func TestDrawGraphShape(t *testing.T) {
	flow := "jobs:\n  a: {}\n  b: {needs: a}\n  c: {needs: a}\n  d: {needs: [b, c]}\n"
	var jobs []forge.Job
	for i, n := range []string{"a", "b", "c", "d"} {
		jobs = append(jobs, forge.Job{ID: int64(i), Name: n, Status: "success"})
	}
	nodes, _ := linkJobs(jobs, []byte(flow))
	got := strings.Join(drawGraph(nodes, false, 80), "\n")
	want := "✓   a  success\n├─┐\n│ ✓ b  success\n│ │\n✓ │ c  success\n├─┘\n✓   d  success"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestDrawGraphNarrowColourAndLoop(t *testing.T) {
	jobs := []forge.Job{{ID: 1, Name: strings.Repeat("long ", 30), Status: "failure"}}
	for _, l := range drawGraph([]graphJob{{Job: jobs[0]}}, false, 50) {
		if utf8.RuneCountInString(l) > 50 || !strings.Contains(l, "…") {
			t.Errorf("width: %q", l)
		}
	}
	if got := drawGraph([]graphJob{{Job: jobs[0]}}, true, 0)[0]; !strings.HasPrefix(got, "\x1b[31m✗\x1b[0m") {
		t.Errorf("colour: %q", got)
	}
	// A file with a loop still draws each job once.
	loop := []graphJob{{Job: forge.Job{Name: "a"}, Needs: []int{1}}, {Job: forge.Job{Name: "b"}, Needs: []int{0}}}
	if got := drawGraph(loop, false, 80); len(got) < 2 {
		t.Errorf("loop: %q", got)
	}
	if _, linked := linkJobs(jobs, []byte("not: [a workflow")); linked {
		t.Error("a bad file links nothing")
	}
}

// graphHost serves one run with two jobs, in the shape of either forge.
func graphHost(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := strings.TrimPrefix(req.URL.Path, "/api/v1")
		switch {
		case p == "/repos/o/r/actions/runs/5":
			_, _ = w.Write([]byte(`{"workflow_id":"gate.yml","commit_sha":"abc","path":".github/workflows/gate.yml","head_sha":"abc"}`))
		case p == "/repos/o/r/actions/runs/5/jobs":
			rows := `[{"id":1,"name":"lint","status":"success","conclusion":"success","task_id":11,"runs_on":["x"],"started_at":"2026-01-01T00:00:00Z","completed_at":"2026-01-01T00:00:12Z"},` +
				`{"id":2,"name":"test","status":"completed","conclusion":"failure","task_id":12,"runs_on":["x"]}]`
			if strings.HasPrefix(req.URL.Path, "/api/v1") {
				_, _ = w.Write([]byte(strings.ReplaceAll(rows, `"completed"`, `"failure"`)))
				return
			}
			_, _ = w.Write([]byte(`{"jobs":` + strings.Replace(rows, `"status":"success"`, `"status":"completed"`, 1) + `}`))
		case p == "/repos/o/r/actions/tasks":
			_, _ = w.Write([]byte(`{"workflow_runs":[{"id":11,"status":"success","run_started_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:01:05Z"}]}`))
		case strings.HasSuffix(p, "workflows/gate.yml"):
			const flow = "jobs:\n  lint: {}\n  test: {needs: lint}\n"
			if strings.Contains(p, "/contents/") {
				_, _ = w.Write([]byte(`{"type":"file","encoding":"base64","content":"` + base64.StdEncoding.EncodeToString([]byte(flow)) + `"}`))
				return
			}
			_, _ = w.Write([]byte(flow))
		case strings.HasSuffix(p, "/artifacts"):
			_, _ = w.Write([]byte(`{"artifacts":[]}`))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func grun(c forge.Client, tty bool, env map[string]string, args ...string) (int, string, string) {
	var o, e bytes.Buffer
	code := Run(context.Background(), args, Env{
		Stdout: &o, Stderr: &e, IsTerminal: tty,
		Getenv:    func(k string) string { return env[k] },
		Width:     func() int { return 100 },
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
	})
	return code, o.String(), e.String()
}

func TestCIJobsGraph(t *testing.T) {
	url := graphHost(t)
	c := forgejo.New(forgejo.Config{BaseURL: url, Repo: "o/r", Token: "t"})
	for name, k := range map[string]struct {
		tty   bool
		env   map[string]string
		args  []string
		graph bool
	}{
		"terminal":  {tty: true, env: map[string]string{"NO_COLOR": "1"}, graph: true},
		"pipe":      {},
		"agent":     {tty: true, env: map[string]string{"CLAUDECODE": "1"}},
		"turned on": {args: []string{"--graph"}, graph: true},
		"off":       {tty: true, args: []string{"--no-graph"}},
	} {
		code, out, errs := grun(c, k.tty, k.env, append([]string{"ci", "jobs", "5"}, k.args...)...)
		drawn := strings.Contains(out, "✓ lint  success  1m5s\n│\n✗ test  failure  (vcs ci log 2)\n")
		rows := strings.Contains(out, "1\tlint\tsuccess\t1\t")
		if code != ExitOK || drawn != k.graph || rows == k.graph {
			t.Errorf("%s: %d %q %q", name, code, out, errs)
		}
	}
	if code, _, _ := grun(c, true, nil, "ci", "jobs", "5", "--graph", "--no-graph"); code != ExitUsage {
		t.Errorf("both flags: %d", code)
	}
	gh := github.New(github.Config{BaseURL: url, Repo: "o/r"})
	if code, out, errs := grun(gh, false, nil, "ci", "jobs", "5", "--graph"); code != ExitOK || !strings.Contains(out, "✓ lint  success  12s\n│\n✗ test  failure") {
		t.Errorf("github: %d %q %q", code, out, errs)
	}
}

// A watch draws the graph of a run again each time one of its jobs changes.
func TestWatchDrawsTheGraph(t *testing.T) {
	var out bytes.Buffer
	env := Env{Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }}
	c := fake{runs: []forge.Run{{ID: 5, Status: "running"}}, jobs: []forge.Job{{ID: 1, Name: "lint", Status: "running"}}}
	tracker := jobTracker{draw: &opts{flags: map[string]string{"graph": "true"}}}
	for range 2 {
		if _, err := tracker.poll(context.Background(), c, env, "abc", "now"); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(out.String(), "● lint  running"); n != 1 {
		t.Errorf("drawn %d times: %q", n, out.String())
	}
}
