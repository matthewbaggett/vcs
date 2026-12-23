package github

import (
	"context"
	"encoding/json"
	"fmt"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.StatusLister = (*Client)(nil)

// CommitStatuses reads every status row of one commit. It gives the commit statuses and the
// check runs, because GitHub Actions reports check runs only.
func (c *Client) CommitStatuses(ctx context.Context, sha string) ([]forge.CommitStatus, error) {
	var out []forge.CommitStatus
	type status struct {
		ID          int64  `json:"id"`
		Context     string `json:"context"`
		State       string `json:"state"`
		TargetURL   string `json:"target_url"`
		Description string `json:"description"`
	}
	err := pages(ctx, c, fmt.Sprintf("repos/%s/commits/%s/statuses", c.cfg.Repo, sha), func(s status) {
		out = append(out, forge.CommitStatus{ID: s.ID, Context: s.Context, Status: s.State, URL: s.TargetURL, Description: s.Description})
	})
	if err != nil {
		return nil, err
	}
	for page := 1; page <= maxPages; page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/commits/%s/check-runs?filter=all&per_page=%d&page=%d", c.cfg.Repo, sha, pageSize, page))
		if err != nil {
			return nil, err
		}
		var rows struct {
			Runs []struct {
				checkRunJSON
				HTMLURL string `json:"html_url"`
				Output  struct {
					Title string `json:"title"`
				} `json:"output"`
			} `json:"check_runs"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("the server did not return check runs for %s", sha)
		}
		for _, r := range rows.Runs {
			out = append(out, forge.CommitStatus{ID: r.ID, Context: r.Name, Status: checkState(r.Status, r.Conclusion), URL: r.HTMLURL, Description: r.Output.Title})
		}
		if len(rows.Runs) < pageSize {
			return out, nil
		}
	}
	return nil, fmt.Errorf("the commit %s has more than %d pages of check runs", sha, maxPages)
}
