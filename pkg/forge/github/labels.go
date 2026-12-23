package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var (
	_ forge.LabelManager     = (*Client)(nil)
	_ forge.MilestoneManager = (*Client)(nil)
)

// LabelList reads every label of the repository.
func (c *Client) LabelList(ctx context.Context) ([]forge.Label, error) {
	var out []forge.Label
	type row struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	err := pages(ctx, c, fmt.Sprintf("repos/%s/labels", c.cfg.Repo), func(r row) {
		out = append(out, forge.Label{ID: r.ID, Name: r.Name, Color: r.Color, Description: r.Description})
	})
	return out, err
}

// LabelCreate makes one label. The color is six hex digits, with or without a leading #.
func (c *Client) LabelCreate(ctx context.Context, name, color, description string) error {
	_, err := c.post(ctx, fmt.Sprintf("repos/%s/labels", c.cfg.Repo), map[string]string{
		"name": name, "color": strings.TrimPrefix(color, "#"), "description": description,
	})
	return err
}

// LabelRename changes the name of one label, found by id. GitHub addresses a label by its name,
// so this finds the name first.
func (c *Client) LabelRename(ctx context.Context, id int64, name string) error {
	all, err := c.LabelList(ctx)
	if err != nil {
		return err
	}
	for _, l := range all {
		if l.ID == id {
			_, err := c.send(ctx, http.MethodPatch, fmt.Sprintf("%s/repos/%s/labels/%s", c.cfg.BaseURL, c.cfg.Repo, url.PathEscape(l.Name)), map[string]string{"new_name": name})
			return err
		}
	}
	return fmt.Errorf("label %d: %w", id, forge.ErrNotFound)
}

// milestoneRow is one milestone. Its number is the id that vcs shows, because every GitHub
// route takes the number.
type milestoneRow struct {
	Number      int64   `json:"number"`
	Title       string  `json:"title"`
	State       string  `json:"state"`
	Open        int     `json:"open_issues"`
	Closed      int     `json:"closed_issues"`
	Due         *string `json:"due_on"`
	Description *string `json:"description"`
}

func (r milestoneRow) out() forge.Milestone {
	m := forge.Milestone{ID: r.Number, Title: r.Title, State: r.State, Open: r.Open, Closed: r.Closed}
	if r.Description != nil {
		m.Description = *r.Description
	}
	if r.Due != nil && len(*r.Due) >= 10 {
		m.Due = (*r.Due)[:10]
	}
	return m
}

// MilestoneList reads every milestone in a state.
func (c *Client) MilestoneList(ctx context.Context, state string) ([]forge.Milestone, error) {
	var out []forge.Milestone
	err := pages(ctx, c, fmt.Sprintf("repos/%s/milestones?state=%s", c.cfg.Repo, state), func(r milestoneRow) {
		out = append(out, r.out())
	})
	return out, err
}

// MilestoneView finds one milestone by number or by title.
func (c *Client) MilestoneView(ctx context.Context, ref string) (forge.Milestone, error) {
	if num, err := strconv.ParseInt(ref, 10, 64); err == nil {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/milestones/%d", c.cfg.Repo, num))
		if err != nil {
			return forge.Milestone{}, err
		}
		var r milestoneRow
		if err := json.Unmarshal(body, &r); err != nil || r.Number == 0 {
			return forge.Milestone{}, fmt.Errorf("the server did not return a milestone")
		}
		return r.out(), nil
	}
	all, err := c.MilestoneList(ctx, "all")
	if err != nil {
		return forge.Milestone{}, err
	}
	for _, m := range all {
		if m.Title == ref {
			return m, nil
		}
	}
	return forge.Milestone{}, fmt.Errorf("milestone %q: %w", ref, forge.ErrNotFound)
}

// MilestoneCreate makes one milestone. It refuses a title that exists, in any state.
func (c *Client) MilestoneCreate(ctx context.Context, title, due, description string) error {
	all, err := c.MilestoneList(ctx, "all")
	if err != nil {
		return err
	}
	for _, m := range all {
		if strings.EqualFold(m.Title, title) {
			return fmt.Errorf("a milestone named %q exists already", title)
		}
	}
	payload := map[string]string{"title": title, "description": description}
	if due != "" {
		// GitHub reads the time in its own zone. Noon keeps the day the same.
		payload["due_on"] = due + "T12:00:00Z"
	}
	_, err = c.post(ctx, fmt.Sprintf("repos/%s/milestones", c.cfg.Repo), payload)
	return err
}
