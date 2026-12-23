package forgejo

import (
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const graphWorkflow = `
jobs:
  warm: {name: Warm}
  call: {name: Prose, uses: ./x.yml}
  test: {}
  ship: {name: Ship}
`

func graphServer(t *testing.T, broken string) *Client {
	t.Helper()
	return newServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if broken != "" && strings.Contains(p, broken) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		body := ""
		switch {
		case strings.HasSuffix(p, "/actions/runs/7"):
			body = `{"id":7,"status":"running","workflow_id":"ci.yml","commit_sha":"abc","started":"2026-12-23T10:00:00Z","stopped":"1970-01-01T00:00:00Z"}`
		case strings.HasSuffix(p, "/actions/runs/7/jobs"):
			body = `[{"id":1,"name":"Warm","status":"success","runs_on":["x"],"task_id":100},
{"id":2,"name":"Prose","status":"success","runs_on":[],"needs":["warm","call.lint"],"task_id":101},
{"id":3,"name":"test (8.4)","status":"running","runs_on":["x"],"needs":["warm"],"task_id":102},
{"id":4,"name":"Ship","status":"waiting","runs_on":["x"],"needs":["test","call","gone"],"task_id":0},
{"id":5,"name":"Prose-1","status":"success","runs_on":["x"],"needs":["warm"],"task_id":5}]`
		case strings.Contains(p, "/contents/.github/workflows/ci.yml"):
			body = `{"content":"` + base64.StdEncoding.EncodeToString([]byte(graphWorkflow)) + `"}`
		case strings.Contains(p, "/contents/"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(p, "/actions/tasks"):
			switch r.URL.Query().Get("page") {
			case "1":
				body = `{"workflow_runs":[{"id":102,"status":"running","run_started_at":"2026-12-23T10:01:00Z","updated_at":"2026-12-23T10:02:00Z"},
{"id":101,"status":"success","run_started_at":"2026-12-23T10:00:30Z","updated_at":"2026-12-23T10:00:40Z"}]}`
			case "2":
				body = `{"workflow_runs":[{"id":100,"status":"success","run_started_at":"2026-12-23T10:00:00Z","updated_at":"2026-12-23T10:00:30Z"}]}`
			default:
				body = `{"workflow_runs":[]}`
			}
		}
		_, _ = w.Write([]byte(body))
	})
}

func TestCIRunGraph(t *testing.T) {
	g, err := graphServer(t, "").CIRunGraph(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Stopped.IsZero() || len(g.Jobs) != 5 {
		t.Fatalf("graph = %+v", g)
	}
	// Ship needs test, and through the wrapper the job that it calls.
	if got := g.Jobs[3].Needs; !slices.Equal(got, []int64{3, 5}) {
		t.Errorf("needs of Ship = %v", got)
	}
	if !g.Jobs[1].Wrapper || !g.Jobs[2].Stopped.IsZero() || g.Jobs[2].Started.IsZero() {
		t.Errorf("jobs = %+v", g.Jobs)
	}
	if got := g.Jobs[0].Stopped.Sub(g.Jobs[0].Started).Seconds(); got != 30 {
		t.Errorf("Warm took %v", got)
	}
	// Task 5 is older than every task that the server holds.
	if len(g.Notes) != 1 || !strings.Contains(g.Notes[0], "no times for 1 jobs") {
		t.Errorf("notes = %q", g.Notes)
	}
}

func TestCIRunGraphGaps(t *testing.T) {
	for broken, note := range map[string]string{"/contents/": "workflow file", "/actions/tasks": "task list"} {
		g, err := graphServer(t, broken).CIRunGraph(context.Background(), 7)
		if err != nil || !strings.Contains(strings.Join(g.Notes, "\n"), note) {
			t.Errorf("%s: notes = %q, err = %v", broken, g.Notes, err)
		}
	}
	for _, broken := range []string{"/runs/7/jobs", "/runs/7"} {
		if _, err := graphServer(t, broken).CIRunGraph(context.Background(), 7); err == nil {
			t.Errorf("%s: no error", broken)
		}
	}
}
