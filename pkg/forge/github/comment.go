package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.CommentManager = (*Client)(nil)

// CommentList reads every comment of an issue or a pull request.
func (c *Client) CommentList(ctx context.Context, n int) ([]forge.CommentRow, error) {
	var out []forge.CommentRow
	for page := 1; page <= 100; page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/issues/%d/comments?per_page=50&page=%d", c.cfg.Repo, n, page))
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
	_, err := c.send(ctx, http.MethodPatch, fmt.Sprintf("%s/repos/%s/issues/comments/%d", c.cfg.BaseURL, c.cfg.Repo, id), map[string]string{"body": body})
	return err
}

// CommentDelete removes one comment.
func (c *Client) CommentDelete(ctx context.Context, id int64) error {
	_, err := c.send(ctx, http.MethodDelete, fmt.Sprintf("%s/repos/%s/issues/comments/%d", c.cfg.BaseURL, c.cfg.Repo, id), nil)
	return err
}

var (
	_ forge.InlineCommentManager = (*Client)(nil)
	_ forge.ThreadReplier        = (*Client)(nil)
)

// InlineEdit replaces the text of one comment on a line of the diff. GitHub keeps these apart
// from the thread comments, so the thread route says not found for their ids.
func (c *Client) InlineEdit(ctx context.Context, id int64, body string) error {
	_, err := c.send(ctx, http.MethodPatch, fmt.Sprintf("%s/repos/%s/pulls/comments/%d", c.cfg.BaseURL, c.cfg.Repo, id), map[string]string{"body": body})
	return err
}

// InlineDelete removes one comment on a line of the diff.
func (c *Client) InlineDelete(ctx context.Context, _ int, id int64) error {
	_, err := c.send(ctx, http.MethodDelete, fmt.Sprintf("%s/repos/%s/pulls/comments/%d", c.cfg.BaseURL, c.cfg.Repo, id), nil)
	return err
}

// ReplyInline answers an inline comment inside its review thread. The reply route needs the
// number of the pull request, so this reads it from the comment first.
func (c *Client) ReplyInline(ctx context.Context, id int64, body string) (int64, string, error) {
	raw, err := c.get(ctx, fmt.Sprintf("repos/%s/pulls/comments/%d", c.cfg.Repo, id))
	if err != nil {
		return 0, "", err
	}
	var parent struct {
		PullRequestURL string `json:"pull_request_url"`
	}
	if err := json.Unmarshal(raw, &parent); err != nil {
		return 0, "", fmt.Errorf("the server did not return comment %d", id)
	}
	n, err := strconv.Atoi(parent.PullRequestURL[strings.LastIndex(parent.PullRequestURL, "/")+1:])
	if err != nil || n < 1 {
		return 0, "", fmt.Errorf("comment %d has no pull request: is it an inline comment? %w", id, forge.ErrNotFound)
	}
	out, err := c.post(ctx, fmt.Sprintf("repos/%s/pulls/%d/comments/%d/replies", c.cfg.Repo, n, id), map[string]string{"body": body})
	if err != nil {
		return 0, "", err
	}
	var made struct {
		ID  int64  `json:"id"`
		URL string `json:"html_url"`
	}
	if err := json.Unmarshal(out, &made); err != nil {
		return 0, "", fmt.Errorf("the server did not return the reply")
	}
	return made.ID, made.URL, nil
}
