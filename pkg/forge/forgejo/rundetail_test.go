package forgejo

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// taskServer holds two pages of tasks, newest first.
func taskServer(t *testing.T, broken string, pages *int) *Client {
	t.Helper()
	return newServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if broken != "" && strings.HasSuffix(p, broken) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		body := `{"workflow_runs":[]}`
		switch {
		case strings.HasSuffix(p, "/actions/runs/7"):
			body = `{"workflow_id":"ci.yml","commit_sha":"abc","status":"running","started":"2026-12-23T10:00:00Z","stopped":"1970-01-01T00:00:00Z"}`
		case strings.HasSuffix(p, "/jobs"):
			body = `[{"id":1,"task_id":100},{"id":2,"task_id":102},{"id":3,"task_id":0},{"id":4,"task_id":5}]`
		case r.URL.Query().Get("page") == "1":
			body = `{"workflow_runs":[{"id":102,"status":"running","run_started_at":"2026-12-23T10:01:00Z","updated_at":"2026-12-23T10:02:00Z"}]}`
		case r.URL.Query().Get("page") == "2":
			body = `{"workflow_runs":[{"id":100,"status":"success","run_started_at":"2026-12-23T10:00:00Z","updated_at":"2026-12-23T10:00:30Z"}]}`
		}
		if pages != nil && strings.HasSuffix(p, "/tasks") {
			*pages++
		}
		_, _ = w.Write([]byte(body))
	})
}

func TestJobTimesReadsOlderPages(t *testing.T) {
	pages := 0
	c := taskServer(t, "", &pages)
	times, err := c.JobTimes(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	// Task 5 is older than every task that the server holds, so the empty third page ends it.
	if len(times) != 2 || pages != 3 || !times[2].Stopped.IsZero() || times[1].Took(times[1].Stopped).Seconds() != 30 {
		t.Errorf("pages %d, times %+v", pages, times)
	}
	d, err := c.RunDetail(context.Background(), 7)
	if err != nil || !d.Stopped.IsZero() || d.Started.IsZero() || d.Workflow != "ci.yml" {
		t.Errorf("detail %+v, %v", d, err)
	}
}

func TestJobTimesFailures(t *testing.T) {
	for _, broken := range []string{"/jobs", "/tasks"} {
		if _, err := taskServer(t, broken, nil).JobTimes(context.Background(), 7); err == nil {
			t.Errorf("%s: no error", broken)
		}
	}
	if _, err := taskServer(t, "/runs/7", nil).RunDetail(context.Background(), 7); err == nil {
		t.Error("no error")
	}
}
