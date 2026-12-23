package forgejo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// RunURL returns the web address of one CI run. The address holds the index of the run, so a
// caller cannot build it from the run id.
func (c *Client) RunURL(ctx context.Context, id int64) (string, error) {
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d", c.cfg.Repo, id))
	if err != nil {
		return "", err
	}
	var run runJSON
	if err := json.Unmarshal(body, &run); err != nil {
		return "", fmt.Errorf("the server did not return run %d", id)
	}
	return run.HTMLURL, nil
}

// CreateLabelledIssue opens an issue that has its label from the start, so no issue ever
// stands without it.
func (c *Client) CreateLabelledIssue(ctx context.Context, title, body string, label int64) (int, error) {
	payload, _ := json.Marshal(map[string]any{"title": title, "body": body, "labels": []int64{label}})
	path := fmt.Sprintf("repos/%s/issues", c.cfg.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/api/v1/"+path, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	c.authorize(req)
	resp, err := c.send(req, path)
	if err != nil {
		return 0, err
	}
	var out struct {
		Number int `json:"number"`
	}
	if json.Unmarshal(resp, &out) != nil || out.Number == 0 {
		return 0, fmt.Errorf("the server gave no issue number")
	}
	return out.Number, nil
}
