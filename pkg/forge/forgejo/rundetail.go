package forgejo

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.RunDescriber = (*Client)(nil)

// maxTaskPages bounds the search for the tasks of an old run.
const maxTaskPages = 40

// RunDetail reads one run.
func (c *Client) RunDetail(ctx context.Context, runID int64) (forge.RunDetail, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d", c.cfg.Repo, runID))
	if err != nil {
		return forge.RunDetail{}, err
	}
	var r struct {
		runJSON
		Started     time.Time `json:"started"`
		Stopped     time.Time `json:"stopped"`
		StartedAt   time.Time `json:"started_at"`
		CompletedAt time.Time `json:"completed_at"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return forge.RunDetail{}, fmt.Errorf("the server did not return run %d", runID)
	}
	r.fill()
	if r.Started.IsZero() {
		r.Started, r.Stopped = r.StartedAt, r.CompletedAt
	}
	return forge.RunDetail{Workflow: r.Workflow, SHA: r.SHA, Status: r.Status, Ref: r.Ref, Title: r.Title, Started: known(r.Started), Stopped: known(r.Stopped)}, nil
}

// known turns the "never" times of the server, the Unix epoch and year 1, into zero.
func known(t time.Time) time.Time {
	if t.Unix() <= 0 {
		return time.Time{}
	}
	return t
}

type taskJSON struct {
	ID      int64     `json:"id"`
	Status  string    `json:"status"`
	Started time.Time `json:"run_started_at"`
	Updated time.Time `json:"updated_at"`
}

// JobTimes reads when each job ran. A job holds no time, but its task does.
func (c *Client) JobTimes(ctx context.Context, runID int64) (map[int64]forge.JobTime, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d/jobs", c.cfg.Repo, runID))
	if err != nil {
		return nil, err
	}
	type job struct {
		ID   int64 `json:"id"`
		Task int64 `json:"task_id"`
		// Gitea puts the times on the job itself.
		Started   time.Time `json:"started_at"`
		Completed time.Time `json:"completed_at"`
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
	var ids []int64
	for _, j := range jobs {
		if j.Task != 0 {
			ids = append(ids, j.Task)
		}
	}
	tasks, err := c.tasks(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64]forge.JobTime{}
	for _, j := range jobs {
		if j.Task == 0 && !known(j.Started).IsZero() {
			out[j.ID] = forge.JobTime{Started: j.Started, Stopped: known(j.Completed)}
			continue
		}
		t, ok := tasks[j.Task]
		if !ok || known(t.Started).IsZero() {
			continue
		}
		at := forge.JobTime{Started: t.Started}
		if t.Status != "running" && t.Status != "waiting" {
			at.Stopped = known(t.Updated)
		}
		out[j.ID] = at
	}
	return out, nil
}

// tasks finds the tasks with these ids. The list is newest first, so the search stops at the
// first page that reaches back past the oldest one.
func (c *Client) tasks(ctx context.Context, ids []int64) (map[int64]taskJSON, error) {
	found := map[int64]taskJSON{}
	if len(ids) == 0 {
		return found, nil
	}
	oldest := slices.Min(ids)
	for page := 1; page <= maxTaskPages && len(found) < len(ids); page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/tasks?page=%d&limit=50", c.cfg.Repo, page))
		if err != nil {
			return nil, err
		}
		var out struct {
			Tasks []taskJSON `json:"workflow_runs"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, fmt.Errorf("the server did not return a task list")
		}
		past := len(out.Tasks) == 0
		for _, t := range out.Tasks {
			if slices.Contains(ids, t.ID) {
				found[t.ID] = t
			}
			past = past || t.ID <= oldest
		}
		if past {
			break
		}
	}
	return found, nil
}
