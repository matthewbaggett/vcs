// Package gitea is the driver of a Gitea server. Gitea and Forgejo share most of their routes, so
// this driver is the Forgejo driver with the calls that differ replaced.
package gitea

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
)

// Client talks to one repository on a Gitea server.
type Client struct {
	*forgejo.Client
	repo string
}

// New builds the driver from the settings that the Forgejo driver takes.
func New(cfg forgejo.Config) *Client { return &Client{Client: forgejo.New(cfg), repo: cfg.Repo} }

var (
	_ forge.Client               = (*Client)(nil)
	_ forge.StatusLister         = (*Client)(nil)
	_ forge.InlineCommentManager = (*Client)(nil)
)

// CommitStatuses reads every status row of one commit. Forgejo also takes the number of a pull
// request here, and Gitea does not. So a number that names no commit reads the head of that pull
// request.
func (c *Client) CommitStatuses(ctx context.Context, ref string) ([]forge.CommitStatus, error) {
	rows, err := c.Client.CommitStatuses(ctx, ref)
	if !errors.Is(err, forge.ErrNotFound) {
		return rows, err
	}
	n, notNumber := strconv.Atoi(ref)
	if notNumber != nil || n < 1 {
		return nil, err
	}
	w, err := c.PRWatch(ctx, n)
	if err != nil {
		return nil, err
	}
	return c.Client.CommitStatuses(ctx, w.HeadSHA)
}

// InlineDelete removes one comment on a line of the diff. Gitea has no delete route under a
// review, and its issue comment route removes an inline comment too. The review walk stays, so
// that an id of another pull request removes nothing.
func (c *Client) InlineDelete(ctx context.Context, pr int, id int64) error {
	if _, err := c.ReviewOfComment(ctx, pr, id); err != nil {
		return err
	}
	return c.CommentDelete(ctx, id)
}

// CIRerun restarts a run, or its failed jobs. Gitea has API routes for both, so a token is
// enough. Forgejo has none, and its driver needs a web session.
func (c *Client) CIRerun(ctx context.Context, runID int64, failedOnly bool) error {
	verb := "rerun"
	if failedOnly {
		jobs, err := c.CIJobs(ctx, runID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(jobs, func(j forge.Job) bool { return j.Status == "failure" || j.Status == "cancelled" }) {
			return fmt.Errorf("run %d has no failed job", runID)
		}
		verb = "rerun-failed-jobs"
	}
	_, err := c.Send(ctx, http.MethodPost, fmt.Sprintf("repos/%s/actions/runs/%d/%s", c.repo, runID, verb), nil)
	return err
}
