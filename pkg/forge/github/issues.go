package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var (
	_ forge.IssueEditor = (*Client)(nil)
	_ forge.Timeliner   = (*Client)(nil)
	_ forge.Newer       = (*Client)(nil)
)

type named struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Number int    `json:"number"`
}

// IssueEdit changes the title, the body, the state, the milestone, or the labels of an issue.
// It resolves each label and the milestone first, so an unknown name stops the call before
// anything changes. GitHub would otherwise make a new label for an unknown name.
func (c *Client) IssueEdit(ctx context.Context, n int, in forge.IssueEdit) error {
	patch := map[string]any{}
	for key, v := range map[string]*string{"title": in.Title, "body": in.Body, "state": in.State} {
		if v != nil {
			patch[key] = *v
		}
	}
	if in.Milestone != nil {
		num, err := c.milestoneNumber(ctx, *in.Milestone)
		if err != nil {
			return err
		}
		patch["milestone"] = num
	}
	add, rm, err := c.labelNames(ctx, in.AddLabels, in.RmLabels)
	if err != nil {
		return err
	}
	base := fmt.Sprintf("%s/repos/%s/issues/%d", c.cfg.BaseURL, c.cfg.Repo, n)
	if len(patch) > 0 {
		if _, err := c.send(ctx, http.MethodPatch, base, patch); err != nil {
			return err
		}
	}
	if len(add) > 0 {
		if _, err := c.send(ctx, http.MethodPost, base+"/labels", map[string]any{"labels": add}); err != nil {
			return err
		}
	}
	if len(rm) == 0 {
		return nil
	}
	// GitHub answers 404 for a label that the issue does not have, so remove only the ones it has.
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/issues/%d", c.cfg.Repo, n))
	if err != nil {
		return err
	}
	var issue itemJSON
	if err := json.Unmarshal(body, &issue); err != nil || issue.Number == 0 {
		return fmt.Errorf("the server did not return issue %d", n)
	}
	for _, have := range issue.labels() {
		for _, l := range rm {
			if have == l {
				if _, err := c.send(ctx, http.MethodDelete, base+"/labels/"+url.PathEscape(l), nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// milestoneNumber finds a milestone by title, then by number. "none" gives nil, which clears it.
func (c *Client) milestoneNumber(ctx context.Context, ref string) (any, error) {
	if ref == "none" {
		return nil, nil
	}
	found := 0
	err := pages(ctx, c, fmt.Sprintf("repos/%s/milestones?state=all", c.cfg.Repo), func(m named) {
		if m.Title == ref {
			found = m.Number
		}
	})
	if err != nil {
		return nil, err
	}
	if found != 0 {
		return found, nil
	}
	if num, err := strconv.Atoi(ref); err == nil {
		return num, nil
	}
	return nil, fmt.Errorf("milestone %q: %w", ref, forge.ErrNotFound)
}

// labelNames gives each label the spelling of the repository. GitHub ignores the letter case.
func (c *Client) labelNames(ctx context.Context, add, rm []string) ([]string, []string, error) {
	if len(add) == 0 && len(rm) == 0 {
		return nil, nil, nil
	}
	var all []string
	if err := pages(ctx, c, fmt.Sprintf("repos/%s/labels", c.cfg.Repo), func(l named) { all = append(all, l.Name) }); err != nil {
		return nil, nil, err
	}
	resolve := func(in []string) ([]string, error) {
		var out []string
		for _, want := range in {
			name := ""
			for _, l := range all {
				if strings.EqualFold(l, want) {
					name = l
				}
			}
			if name == "" {
				return nil, fmt.Errorf("label %q: %w", want, forge.ErrNotFound)
			}
			out = append(out, name)
		}
		return out, nil
	}
	a, err := resolve(add)
	if err != nil {
		return nil, nil, err
	}
	r, err := resolve(rm)
	return a, r, err
}

type login struct {
	Login string `json:"login"`
}

type eventJSON struct {
	ID        int64  `json:"id"`
	Event     string `json:"event"`
	Created   string `json:"created_at"`
	Submitted string `json:"submitted_at"`
	Body      string `json:"body"`
	SHA       string `json:"sha"`
	CommitID  string `json:"commit_id"`
	Message   string `json:"message"`
	Actor     *login `json:"actor"`
	User      *login `json:"user"`
	Author    *struct {
		Name string `json:"name"`
		Date string `json:"date"`
	} `json:"author"`
	Label  named `json:"label"`
	Rename struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"rename"`
}

// eventTypes gives the common events the names that Forgejo uses. Other events keep their names.
var eventTypes = map[string]string{
	"commented": "comment", "labeled": "label", "unlabeled": "label", "renamed": "change_title",
	"committed": "pull_push", "head_ref_force_pushed": "pull_push", "referenced": "commit_ref",
	"closed": "close", "reopened": "reopen", "merged": "merge_pull", "reviewed": "review",
	"assigned": "assignees", "unassigned": "assignees", "head_ref_deleted": "delete_branch",
	"milestoned": "milestone", "demilestoned": "milestone",
}

func (e eventJSON) row() forge.TimelineEvent {
	out := forge.TimelineEvent{ID: e.ID, Created: e.Created, Type: e.Event, Detail: e.Body}
	if t, ok := eventTypes[e.Event]; ok {
		out.Type = t
	}
	switch {
	case e.Actor != nil:
		out.User = e.Actor.Login
	case e.User != nil:
		out.User = e.User.Login
	case e.Author != nil:
		out.User = e.Author.Name
	}
	if out.Created == "" {
		out.Created = e.Submitted
	}
	if out.Created == "" && e.Author != nil {
		out.Created = e.Author.Date
	}
	switch e.Event {
	case "labeled":
		out.Detail = "+" + e.Label.Name
	case "unlabeled":
		out.Detail = "-" + e.Label.Name
	case "renamed":
		out.Detail = e.Rename.From + " -> " + e.Rename.To
	case "committed":
		out.Detail = "push " + e.SHA
	case "head_ref_force_pushed":
		out.Detail = "force-push " + e.CommitID
	case "referenced":
		out.Detail = e.CommitID
	}
	return out
}

// IssueTimeline reads every event of one issue or pull request, oldest first.
func (c *Client) IssueTimeline(ctx context.Context, n int) ([]forge.TimelineEvent, error) {
	var out []forge.TimelineEvent
	err := pages(ctx, c, fmt.Sprintf("repos/%s/issues/%d/timeline", c.cfg.Repo, n), func(e eventJSON) {
		out = append(out, e.row())
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Created != out[j].Created {
			return out[i].Created < out[j].Created
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

type newJSON struct {
	Number int       `json:"number"`
	Title  string    `json:"title"`
	User   login     `json:"user"`
	PR     *struct{} `json:"pull_request"`
}

func (c *Client) newestIssues(ctx context.Context, state string, size, page int) ([]newJSON, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/issues?sort=created&direction=desc&state=%s&per_page=%d&page=%d", c.cfg.Repo, state, size, page))
	if err != nil {
		return nil, err
	}
	var rows []newJSON
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("the server did not return a list of issues")
	}
	return rows, nil
}

// IssuesNewer lists the items with an index higher than mark, newest first. It reads newest first and
// stops at the first page that holds an index at or below the mark.
func (c *Client) IssuesNewer(ctx context.Context, mark int, state string, anyKind bool) ([]forge.NewItem, error) {
	var out []forge.NewItem
	for page := 1; page <= maxPages; page++ {
		rows, err := c.newestIssues(ctx, state, pageSize, page)
		if err != nil {
			return nil, err
		}
		reached := len(rows) < pageSize
		for _, r := range rows {
			if r.Number <= mark {
				reached = true
				continue
			}
			kind := "issue"
			if r.PR != nil {
				if !anyKind {
					continue
				}
				kind = "pr"
			}
			out = append(out, forge.NewItem{Number: r.Number, Kind: kind, Author: r.User.Login, Title: r.Title})
		}
		if reached {
			sort.SliceStable(out, func(i, j int) bool { return out[i].Number > out[j].Number })
			return out, nil
		}
	}
	return nil, fmt.Errorf("more than %d pages of issues are newer than %d", maxPages, mark)
}

// TopIndex returns the highest index of any issue or pull request, in any state, or 0.
func (c *Client) TopIndex(ctx context.Context) (int, error) {
	rows, err := c.newestIssues(ctx, "all", 1, 1)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	return rows[0].Number, nil
}
