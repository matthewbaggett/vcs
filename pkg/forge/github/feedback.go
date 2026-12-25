package github

import (
	"context"
	"strconv"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var (
	_ forge.FeedbackReader = (*Client)(nil)
	_ forge.EventReader    = (*Client)(nil)
)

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

// PRBody returns the text of a pull request.
func (c *Client) PRBody(ctx context.Context, n int) (string, error) {
	return forge.BodyOf(ctx, c.get, c.cfg.Repo, n)
}

// People returns the logins of one pull request.
func (c *Client) People(ctx context.Context, n int) (forge.People, error) {
	return forge.PeopleOf(ctx, c.get, c.cfg.Repo, n)
}

// Comments reads the thread comments of one issue or pull request.
func (c *Client) Comments(ctx context.Context, n int) ([]forge.FeedbackRow, error) {
	return forge.CommentsOf(ctx, c.get, c.cfg.Repo, n, "per_page")
}

// Assignees returns the logins that can hold an issue of the repository.
func (c *Client) Assignees(ctx context.Context) ([]string, error) {
	return forge.AssigneesOf(ctx, c.get, c.cfg.Repo, "per_page")
}
