package github

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.Reader = (*Client)(nil)

const (
	pageSize = 100
	maxPages = 1000
)

type itemJSON struct {
	Assignees []forge.Login `json:"assignees"`
	Reviewers []forge.Login `json:"requested_reviewers"`
	ID        int64         `json:"id"`
	HTMLURL   string        `json:"html_url"`
	Number    int           `json:"number"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Body   string `json:"body"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Milestone *struct {
		Title string `json:"title"`
	} `json:"milestone"`
	Head struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	// The issues route sets this on each pull request that it lists.
	PullRequest *struct{} `json:"pull_request"`
}

func (it itemJSON) labels() []string {
	out := make([]string, 0, len(it.Labels))
	for _, l := range it.Labels {
		out = append(out, l.Name)
	}
	return out
}

func (it itemJSON) milestone() string {
	if it.Milestone == nil {
		return ""
	}
	return it.Milestone.Title
}

// keep applies the filters that the list routes do not take. GitHub has no text search on a
// list route, so the query is a match on the title or the body, with any letter case.
func keep(it itemJSON, f forge.ListFilter) bool {
	if f.Milestone != "" && it.milestone() != f.Milestone {
		return false
	}
	have := it.labels()
	for _, l := range f.Labels {
		if !slices.Contains(have, l) {
			return false
		}
	}
	q := strings.ToLower(f.Query)
	return strings.Contains(strings.ToLower(it.Title), q) || strings.Contains(strings.ToLower(it.Body), q)
}

// pages reads every page of a list route and gives each page to add.
func pages[T any](ctx context.Context, c *Client, route string, add func(T)) error {
	sep := "?"
	if strings.Contains(route, "?") {
		sep = "&"
	}
	for page := 1; page <= maxPages; page++ {
		body, err := c.get(ctx, fmt.Sprintf("%s%sper_page=%d&page=%d", route, sep, pageSize, page))
		if err != nil {
			return err
		}
		var rows []T
		if err := json.Unmarshal(body, &rows); err != nil {
			return fmt.Errorf("the server did not return a list for %s", route)
		}
		for _, r := range rows {
			add(r)
		}
		if len(rows) < pageSize {
			return nil
		}
	}
	return fmt.Errorf("the list %s has more than %d pages", route, maxPages)
}

// listItems reads a list route, newest first, and applies the filter.
func (c *Client) listItems(ctx context.Context, route string, f forge.ListFilter, want func(itemJSON) bool) ([]itemJSON, error) {
	state := f.State
	if state == "" {
		state = "open"
	}
	var out []itemJSON
	err := pages(ctx, c, fmt.Sprintf("repos/%s/%s?state=%s", c.cfg.Repo, route, state), func(it itemJSON) {
		if want(it) && keep(it, f) {
			out = append(out, it)
		}
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, err
}

// PRList lists pull requests, newest first. The list route does not say whether a pull request
// merges clean, so this reads each open one once more.
func (c *Client) PRList(ctx context.Context, f forge.ListFilter) ([]forge.PRInfo, error) {
	items, err := c.listItems(ctx, "pulls", f, func(itemJSON) bool { return true })
	if err != nil {
		return nil, err
	}
	out := make([]forge.PRInfo, 0, len(items))
	for _, it := range items {
		p := forge.PRInfo{
			Number: it.Number, Title: it.Title, Head: it.Head.Ref, HeadSHA: it.Head.SHA, Base: it.Base.Ref,
			Labels: it.labels(), Milestone: it.milestone(), Author: it.User.Login, Assignees: forge.Logins(it.Assignees), Reviewers: forge.Logins(it.Reviewers),
		}
		if it.State == "open" {
			body, err := c.get(ctx, fmt.Sprintf("repos/%s/pulls/%d", c.cfg.Repo, it.Number))
			if err != nil {
				return nil, err
			}
			var pr prJSON
			if err := json.Unmarshal(body, &pr); err != nil {
				return nil, fmt.Errorf("the server did not return pull request %d", it.Number)
			}
			p.Mergeable = pr.Mergeable != nil && *pr.Mergeable
		}
		out = append(out, p)
	}
	return out, nil
}

// IssueList lists issues, newest first. The issues route also lists pull requests, so this
// drops them.
func (c *Client) IssueList(ctx context.Context, f forge.ListFilter) ([]forge.IssueInfo, error) {
	items, err := c.listItems(ctx, "issues", f, func(it itemJSON) bool { return it.PullRequest == nil })
	if err != nil {
		return nil, err
	}
	out := make([]forge.IssueInfo, 0, len(items))
	for _, it := range items {
		out = append(out, forge.IssueInfo{
			Number: it.Number, Title: it.Title, State: it.State,
			Labels: it.labels(), Milestone: it.milestone(), Author: it.User.Login, Assignees: forge.Logins(it.Assignees), URL: it.HTMLURL,
		})
	}
	return out, nil
}

// IssueView reads one issue with its body and its comments.
func (c *Client) IssueView(ctx context.Context, n int) (forge.IssueInfo, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/issues/%d", c.cfg.Repo, n))
	if err != nil {
		return forge.IssueInfo{}, err
	}
	var it itemJSON
	if err := json.Unmarshal(body, &it); err != nil || it.Number == 0 {
		return forge.IssueInfo{}, fmt.Errorf("the server did not return issue %d", n)
	}
	out := forge.IssueInfo{
		Number: it.Number, Title: it.Title, State: it.State,
		Labels: it.labels(), Milestone: it.milestone(), Body: it.Body, Assignees: forge.Logins(it.Assignees),
		ID: it.ID, URL: it.HTMLURL,
	}
	type commentJSON struct {
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		Created string `json:"created_at"`
		Body    string `json:"body"`
	}
	err = pages(ctx, c, fmt.Sprintf("repos/%s/issues/%d/comments", c.cfg.Repo, n), func(r commentJSON) {
		out.Comments = append(out.Comments, forge.Comment{Author: r.User.Login, Created: r.Created, Body: r.Body})
	})
	if err != nil {
		return forge.IssueInfo{}, err
	}
	return out, nil
}
