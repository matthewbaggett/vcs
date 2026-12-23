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
		Path string `json:"path"`
		SHA  string `json:"head_sha"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return forge.RunDetail{}, fmt.Errorf("the server did not return run %d", runID)
	}
	return forge.RunDetail{Workflow: r.Path, SHA: r.SHA}, nil
}

// JobTimes reads how long each job took, or has run so far.
func (c *Client) JobTimes(ctx context.Context, runID int64) (map[int64]time.Duration, error) {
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
	out := map[int64]time.Duration{}
	for _, j := range rows.Jobs {
		if j.Started == nil {
			continue
		}
		end := time.Now()
		if j.Ended != nil {
			end = *j.Ended
		}
		if end.After(*j.Started) {
			out[j.ID] = end.Sub(*j.Started)
		}
	}
	return out, nil
}
