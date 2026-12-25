package gitea

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// Gitea can reply to a review comment and resolve it. Forgejo has no API route for either. On
// Gitea the id of a thread is the id of an inline comment.

var (
	_ forge.ThreadReplier  = (*Client)(nil)
	_ forge.ThreadManager  = (*Client)(nil)
	_ forge.FeedbackReader = (*Client)(nil)
)

// ThreadResolve marks the thread of one inline comment resolved, or open again.
func (c *Client) ThreadResolve(ctx context.Context, thread string, resolved bool) error {
	id, err := strconv.ParseInt(thread, 10, 64)
	if err != nil || id < 1 {
		return fmt.Errorf("thread %q: a thread id on Gitea is the number of an inline comment: %w", thread, forge.ErrNotFound)
	}
	verb := "resolve"
	if !resolved {
		verb = "unresolve"
	}
	_, err = c.Send(ctx, http.MethodPost, fmt.Sprintf("repos/%s/pulls/comments/%d/%s", c.repo, id, verb), nil)
	return err
}

// ReplyInline replies to one inline comment. The route needs the number of the pull request, and
// Gitea gives no way from a comment to it. So this searches the open pull requests.
func (c *Client) ReplyInline(ctx context.Context, id int64, body string) (int64, string, error) {
	pr, err := c.pullOfComment(ctx, id)
	if err != nil {
		return 0, "", err
	}
	raw, err := c.Send(ctx, http.MethodPost, fmt.Sprintf("repos/%s/pulls/%d/comments/%d/replies", c.repo, pr, id), map[string]string{"body": body})
	var he *forge.Error
	if errors.Is(err, forge.ErrNotFound) || (errors.As(err, &he) && he.Status == http.StatusMethodNotAllowed) {
		// The comment exists, so the route does not. Gitea has it from 1.27.
		return 0, "", fmt.Errorf("this server has no reply route. Gitea has one from 1.27: %w", forge.ErrUnsupported)
	}
	if err != nil {
		return 0, "", err
	}
	var out struct {
		ID  int64  `json:"id"`
		URL string `json:"html_url"`
	}
	if json.Unmarshal(raw, &out) != nil || out.ID == 0 {
		return 0, "", fmt.Errorf("the server did not return the new comment")
	}
	return out.ID, out.URL, nil
}

func (c *Client) pullOfComment(ctx context.Context, id int64) (int, error) {
	prs, err := c.FeedbackPRs(ctx, "", true)
	if err != nil {
		return 0, err
	}
	for _, pr := range prs {
		_, err := c.ReviewOfComment(ctx, pr, id)
		if err == nil {
			return pr, nil
		}
		if !errors.Is(err, forge.ErrNotFound) {
			return 0, err
		}
	}
	return 0, fmt.Errorf("no open pull request has the inline comment %d: %w", id, forge.ErrNotFound)
}

// Feedback reads the feedback as the Forgejo driver does, and adds the thread of each inline
// comment and whether someone resolved it.
func (c *Client) Feedback(ctx context.Context, n int) ([]forge.FeedbackRow, error) {
	rows, err := c.Client.Feedback(ctx, n)
	if err != nil {
		return nil, err
	}
	var resolved map[int64]bool
	for i, r := range rows {
		if r.Kind != "inline" {
			continue
		}
		if resolved == nil {
			if resolved, err = c.resolvedComments(ctx, n); err != nil {
				return nil, err
			}
		}
		rows[i].Thread = strconv.FormatInt(r.ID, 10)
		rows[i].Resolved = strconv.FormatBool(resolved[r.ID])
	}
	return rows, nil
}

// resolvedComments tells which inline comments of a pull request someone resolved.
func (c *Client) resolvedComments(ctx context.Context, pr int) (map[int64]bool, error) {
	out := map[int64]bool{}
	for page := 1; page <= 20; page++ {
		raw, err := c.Send(ctx, http.MethodGet, fmt.Sprintf("repos/%s/pulls/%d/reviews?page=%d&limit=50", c.repo, pr, page), nil)
		if err != nil {
			return nil, err
		}
		var reviews []struct {
			ID    int64 `json:"id"`
			Count int   `json:"comments_count"`
		}
		if json.Unmarshal(raw, &reviews) != nil {
			return nil, fmt.Errorf("the server did not return reviews for %d", pr)
		}
		for _, r := range reviews {
			if r.Count == 0 {
				continue
			}
			raw, err := c.Send(ctx, http.MethodGet, fmt.Sprintf("repos/%s/pulls/%d/reviews/%d/comments", c.repo, pr, r.ID), nil)
			if err != nil {
				return nil, err
			}
			var comments []struct {
				ID       int64            `json:"id"`
				Resolver *json.RawMessage `json:"resolver"`
			}
			if json.Unmarshal(raw, &comments) != nil {
				return nil, fmt.Errorf("the server did not return the comments of review %d", r.ID)
			}
			for _, m := range comments {
				out[m.ID] = m.Resolver != nil
			}
		}
		if len(reviews) < 50 {
			break
		}
	}
	return out, nil
}
