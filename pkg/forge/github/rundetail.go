package github

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.RunDescriber = (*Client)(nil)

// RunDetail reads the workflow file path and the commit of one run.
func (c *Client) RunDetail(ctx context.Context, runID int64) (forge.RunDetail, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d", c.cfg.Repo, runID))
	if err != nil {
		return forge.RunDetail{}, err
	}
	var r struct {
		Path       string     `json:"path"`
		SHA        string     `json:"head_sha"`
		Status     string     `json:"status"`
		Conclusion string     `json:"conclusion"`
		Branch     string     `json:"head_branch"`
		Title      string     `json:"display_title"`
		Started    *time.Time `json:"run_started_at"`
		Updated    *time.Time `json:"updated_at"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return forge.RunDetail{}, fmt.Errorf("the server did not return run %d", runID)
	}
	d := forge.RunDetail{Workflow: r.Path, SHA: r.SHA, Status: r.Conclusion, Ref: r.Branch, Title: r.Title}
	if r.Started != nil {
		d.Started = *r.Started
	}
	switch {
	case r.Status == "completed" && r.Updated != nil:
		d.Stopped = *r.Updated
	case r.Status == "in_progress":
		d.Status = "running"
	case d.Status == "":
		d.Status = r.Status
	}
	return d, nil
}

// JobTimes reads when each job ran.
func (c *Client) JobTimes(ctx context.Context, runID int64) (map[int64]forge.JobTime, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d/jobs?per_page=100", c.cfg.Repo, runID))
	if err != nil {
		return nil, err
	}
	var rows struct {
		Jobs []struct {
			ID      int64      `json:"id"`
			Started *time.Time `json:"started_at"`
			Ended   *time.Time `json:"completed_at"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("the server did not return a job list for run %d", runID)
	}
	out := map[int64]forge.JobTime{}
	for _, j := range rows.Jobs {
		if j.Started == nil {
			continue
		}
		at := forge.JobTime{Started: *j.Started}
		if j.Ended != nil {
			at.Stopped = *j.Ended
		}
		out[j.ID] = at
	}
	return out, nil
}
