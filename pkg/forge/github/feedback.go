package github

import (
	"context"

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

// Feedback reads the comments, the reviews, and the inline comments of one pull request.
func (c *Client) Feedback(ctx context.Context, n int) ([]forge.FeedbackRow, error) {
	return forge.FeedbackOf(ctx, c.get, c.cfg.Repo, n, true)
}
