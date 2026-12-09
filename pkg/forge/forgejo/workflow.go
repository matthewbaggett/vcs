package forgejo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// WorkflowDispatch starts one run of a workflow file at a branch or tag. The server answers 204
// with no body, so there is no run id to return.
func (c *Client) WorkflowDispatch(ctx context.Context, file, ref string) error {
	err := c.sendJSON(ctx, "POST", fmt.Sprintf("repos/%s/actions/workflows/%s/dispatches", c.cfg.Repo, url.PathEscape(file)), map[string]string{"ref": ref})
	return err
}

// workflowDirs are the folders where Forgejo looks for a workflow file, in its order.
var workflowDirs = []string{".forgejo/workflows", ".gitea/workflows", ".github/workflows"}

// WorkflowFile reads a workflow file at a ref. It tries each workflow folder in turn.
func (c *Client) WorkflowFile(ctx context.Context, file, ref string) ([]byte, error) {
	for _, dir := range workflowDirs {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/raw/%s/%s?ref=%s", c.cfg.Repo, dir, url.PathEscape(file), url.QueryEscape(ref)))
		if errors.Is(err, forge.ErrNotFound) {
			continue
		}
		return body, err
	}
	return nil, fmt.Errorf("workflow file %s at ref %s: %w", file, ref, forge.ErrNotFound)
}

// WorkflowDispatchRun starts one run with inputs. A 204 gives no run address. A body with an
// html_url or url gives it. A 404 is either a missing route or a missing workflow, so the method
// reads the workflow file to tell the two apart.
func (c *Client) WorkflowDispatchRun(ctx context.Context, d forge.Dispatch) (string, error) {
	payload := map[string]any{"ref": d.Ref}
	if len(d.Inputs) > 0 {
		payload["inputs"] = d.Inputs
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("repos/%s/actions/workflows/%s/dispatches", c.cfg.Repo, url.PathEscape(d.File))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/api/v1/"+path, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	c.authorize(req)
	body, err := c.send(req, path)
	if errors.Is(err, forge.ErrNotFound) {
		if _, ferr := c.WorkflowFile(ctx, d.File, d.Ref); ferr != nil {
			return "", fmt.Errorf("workflow file %s is not in the repository at ref %s: %w", d.File, d.Ref, forge.ErrNotFound)
		}
		return "", fmt.Errorf("POST %s answered 404 but %s exists at ref %s: %w", path, d.File, d.Ref, forge.ErrNoDispatchRoute)
	}
	if err != nil {
		return "", err
	}
	var out struct {
		HTMLURL string `json:"html_url"`
		URL     string `json:"url"`
	}
	if len(bytes.TrimSpace(body)) > 0 && json.Unmarshal(body, &out) == nil {
		if out.HTMLURL != "" {
			return out.HTMLURL, nil
		}
		return out.URL, nil
	}
	return "", nil
}
