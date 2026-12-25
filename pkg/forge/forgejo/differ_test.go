package forgejo

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// A server that links a package twice answers 400 with no word of why. The link holds, so it
// counts as done. A 400 for a package with no link stays an error.
func TestPackageLinkThatAlreadyHolds(t *testing.T) {
	for name, tc := range map[string]struct {
		rows string
		ok   bool
	}{
		"linked here":      {`[{"type":"generic","name":"tool","repository":{"full_name":"o/r"}}]`, true},
		"linked elsewhere": {`[{"type":"generic","name":"tool","repository":{"full_name":"o/other"}}]`, false},
		"another name":     {`[{"type":"generic","name":"tool2","repository":{"full_name":"o/r"}}]`, false},
		"not linked":       {`[{"type":"generic","name":"tool","repository":null}]`, false},
	} {
		c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				http.Error(w, `{"message":"invalid argument"}`, http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(tc.rows))
		})
		if err := c.PackageLink(context.Background(), "tool"); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Forgejo 15 has no route for the jobs of a run. The verb then says that the server cannot do it.
func TestJobsOnAServerWithNoJobList(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/repos/o/r/actions/runs/1" {
			_, _ = w.Write([]byte(`{"id":1}`))
			return
		}
		http.NotFound(w, r)
	})
	if _, err := c.CIJobs(context.Background(), 1); !errors.Is(err, forge.ErrUnsupported) {
		t.Errorf("a run that exists: %v", err)
	}
	if _, err := c.CIJobs(context.Background(), 2); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("a run that does not exist: %v", err)
	}
}

// Gitea names most fields of a run and a job differently, and splits the status in two.
func TestGiteaRunsAndJobs(t *testing.T) {
	const run = `{"id":7,"run_number":3,"status":"completed","conclusion":"success","head_branch":"main","head_sha":"abc","display_title":"Add it","path":"ci.yml@refs/heads/main","started_at":"2026-01-02T03:04:05Z","completed_at":"2026-01-02T03:05:05Z"}`
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/repos/o/r/actions/runs":
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(`{"workflow_runs":[` + run + `]}`))
				return
			}
			_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
		case "/api/v1/repos/o/r/actions/runs/7":
			_, _ = w.Write([]byte(run))
		case "/api/v1/repos/o/r/actions/runs/7/jobs":
			_, _ = w.Write([]byte(`{"jobs":[],"workflow_jobs":[{"id":9,"name":"test","status":"in_progress","run_attempt":2,"labels":["ubuntu-latest"],"started_at":"2026-01-02T03:04:05Z"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	runs, err := c.CIRuns(ctx, forge.RunFilter{Status: "success", Branch: "main", SHA: "abc"})
	if err != nil || len(runs) != 1 || runs[0].Index != 3 || runs[0].Workflow != "ci.yml" || runs[0].Title != "Add it" {
		t.Errorf("runs: %+v %v", runs, err)
	}
	d, err := c.RunDetail(ctx, 7)
	if err != nil || d.Status != "success" || d.SHA != "abc" || d.Stopped.Sub(d.Started).Seconds() != 60 {
		t.Errorf("detail: %+v %v", d, err)
	}
	jobs, err := c.CIJobs(ctx, 7)
	if err != nil || len(jobs) != 1 || jobs[0].Status != "running" || jobs[0].Attempt != 2 || jobs[0].NoLog {
		t.Errorf("jobs: %+v %v", jobs, err)
	}
	times, err := c.JobTimes(ctx, 7)
	if err != nil || times[9].Started.IsZero() || !times[9].Stopped.IsZero() {
		t.Errorf("times: %+v %v", times, err)
	}
}
