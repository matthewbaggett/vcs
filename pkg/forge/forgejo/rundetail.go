package forgejo

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.RunDescriber = (*Client)(nil)

// RunDetail reads the workflow file name and the commit of one run.
func (c *Client) RunDetail(ctx context.Context, runID int64) (forge.RunDetail, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d", c.cfg.Repo, runID))
	if err != nil {
		return forge.RunDetail{}, err
	}
	var r struct {
		Workflow string `json:"workflow_id"`
		SHA      string `json:"commit_sha"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return forge.RunDetail{}, fmt.Errorf("the server did not return run %d", runID)
	}
	return forge.RunDetail{Workflow: r.Workflow, SHA: r.SHA}, nil
}

// JobTimes reads the time of each job. A job holds no time, but its task does. This reads the
// newest tasks only, so an old run has no times.
func (c *Client) JobTimes(ctx context.Context, runID int64) (map[int64]time.Duration, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d/jobs", c.cfg.Repo, runID))
	if err != nil {
		return nil, err
	}
	type job struct {
		ID   int64 `json:"id"`
		Task int64 `json:"task_id"`
	}
	var jobs []job
	if json.Unmarshal(body, &jobs) != nil {
		var wrapped struct {
			Jobs []job `json:"workflow_jobs"`
		}
		if err := json.Unmarshal(body, &wrapped); err != nil {
			return nil, fmt.Errorf("the server did not return a job list for run %d", runID)
		}
		jobs = wrapped.Jobs
	}
	body, err = c.get(ctx, fmt.Sprintf("repos/%s/actions/tasks?limit=50", c.cfg.Repo))
	if err != nil {
		return nil, err
	}
	var tasks struct {
		Rows []struct {
			ID      int64     `json:"id"`
			Status  string    `json:"status"`
			Started time.Time `json:"run_started_at"`
			Updated time.Time `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	if err := json.Unmarshal(body, &tasks); err != nil {
		return nil, fmt.Errorf("the server did not return a task list")
	}
	byTask := map[int64]time.Duration{}
	for _, t := range tasks.Rows {
		end := t.Updated
		if t.Status == "running" {
			end = time.Now()
		}
		if t.Started.Year() > 1970 && end.After(t.Started) {
			byTask[t.ID] = end.Sub(t.Started)
		}
	}
	out := map[int64]time.Duration{}
	for _, j := range jobs {
		if d, ok := byTask[j.Task]; ok {
			out[j.ID] = d
		}
	}
	return out, nil
}
