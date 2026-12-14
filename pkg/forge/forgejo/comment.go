package forgejo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.CommentManager = (*Client)(nil)

// CommentList reads every comment of an issue or a pull request.
func (c *Client) CommentList(ctx context.Context, n int) ([]forge.CommentRow, error) {
	var out []forge.CommentRow
	for page := 1; page <= 100; page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/issues/%d/comments?page=%d&limit=50", c.cfg.Repo, n, page))
		if err != nil {
			return nil, err
		}
		var rows []struct {
			ID   int64 `json:"id"`
			User struct {
				Login string `json:"login"`
			} `json:"user"`
			Created string `json:"created_at"`
			Updated string `json:"updated_at"`
			Body    string `json:"body"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("the server did not return comments for %d", n)
		}
		for _, r := range rows {
			out = append(out, forge.CommentRow{ID: r.ID, Author: r.User.Login, Created: r.Created, Updated: r.Updated, Body: r.Body})
		}
		if len(rows) < 50 {
			break
		}
	}
	return out, nil
}

// CommentEdit replaces the text of one comment.
func (c *Client) CommentEdit(ctx context.Context, id int64, body string) error {
	_, err := c.call(ctx, http.MethodPatch, fmt.Sprintf("repos/%s/issues/comments/%d", c.cfg.Repo, id), map[string]string{"body": body})
	return err
}

// CommentDelete removes one comment.
func (c *Client) CommentDelete(ctx context.Context, id int64) error {
	_, err := c.call(ctx, http.MethodDelete, fmt.Sprintf("repos/%s/issues/comments/%d", c.cfg.Repo, id), nil)
	return err
}

var _ forge.InlineCommentManager = (*Client)(nil)

// InlineEdit replaces the text of one comment on a line of the diff. Forgejo keeps these in the
// same route as the thread comments.
func (c *Client) InlineEdit(ctx context.Context, id int64, body string) error {
	return c.CommentEdit(ctx, id, body)
}

// InlineDelete removes one comment on a line of the diff. The route that deletes a thread comment
// answers ok for an inline comment and removes nothing, so this goes through the review that
// holds the comment. That route needs the number of the pull request.
func (c *Client) InlineDelete(ctx context.Context, pr int, id int64) error {
	if pr < 1 {
		return fmt.Errorf("deleting an inline comment on Forgejo needs the pull request. Pass --pr <number>")
	}
	for page := 1; page <= 20; page++ {
		raw, err := c.get(ctx, fmt.Sprintf("repos/%s/pulls/%d/reviews?page=%d&limit=50", c.cfg.Repo, pr, page))
		if err != nil {
			return err
		}
		var reviews []struct {
			ID            int64 `json:"id"`
			CommentsCount int   `json:"comments_count"`
		}
		if err := json.Unmarshal(raw, &reviews); err != nil {
			return fmt.Errorf("the server did not return reviews for %d", pr)
		}
		for _, r := range reviews {
			if r.CommentsCount == 0 {
				continue
			}
			cm, err := c.get(ctx, fmt.Sprintf("repos/%s/pulls/%d/reviews/%d/comments", c.cfg.Repo, pr, r.ID))
			if err != nil {
				return err
			}
			var rows []struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal(cm, &rows); err != nil {
				return fmt.Errorf("the server did not return the comments of review %d", r.ID)
			}
			for _, row := range rows {
				if row.ID == id {
					_, err := c.call(ctx, http.MethodDelete, fmt.Sprintf("repos/%s/pulls/%d/reviews/%d/comments/%d", c.cfg.Repo, pr, r.ID, id), nil)
					return err
				}
			}
		}
		if len(reviews) < 50 {
			break
		}
	}
	return fmt.Errorf("pull request %d has no inline comment %d: %w", pr, id, forge.ErrNotFound)
}
