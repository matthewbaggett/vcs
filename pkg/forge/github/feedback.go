package github

import (
	"context"
	"strconv"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.FeedbackReader = (*Client)(nil)

// CurrentUser returns the login of the signed-in user.
func (c *Client) CurrentUser(ctx context.Context) (string, error) {
	return forge.LoginOf(ctx, c.get)
}

// FeedbackPRs lists the open pull requests in scope for a login.
func (c *Client) FeedbackPRs(ctx context.Context, login string, all bool) ([]int, error) {
	return forge.OpenPRsFor(ctx, c.get, c.cfg.Repo, login, all, "per_page")
}

// Feedback reads the comments, the reviews, and the inline comments of one pull request. Each
// inline comment also carries the id of its review thread and whether the thread is resolved.
func (c *Client) Feedback(ctx context.Context, n int) ([]forge.FeedbackRow, error) {
	rows, err := forge.FeedbackOf(ctx, c.get, c.cfg.Repo, n, true)
	if err != nil {
		return nil, err
	}
	hasInline := false
	for _, r := range rows {
		hasInline = hasInline || r.Kind == "inline"
	}
	if !hasInline {
		return rows, nil
	}
	threads, err := c.threads(ctx, n)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if t, ok := threads[r.ID]; ok && r.Kind == "inline" {
			rows[i].Thread = t.ID
			rows[i].Resolved = strconv.FormatBool(t.Resolved)
		}
	}
	return rows, nil
}
