package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var (
	_ forge.WorkflowRunner     = (*Client)(nil)
	_ forge.WorkflowDispatcher = (*Client)(nil)
)

// workflowPath gives the repository path of a workflow file. A bare name is in .github/workflows.
func workflowPath(file string) string {
	if strings.Contains(file, "/") {
		return strings.TrimPrefix(file, "/")
	}
	return ".github/workflows/" + file
}

// workflowID gives the last part of a workflow path. The dispatch route takes the file name.
func workflowID(file string) string {
	return file[strings.LastIndex(file, "/")+1:]
}

// WorkflowFile reads a workflow file at a ref through the contents route. A missing file gives ErrNotFound.
func (c *Client) WorkflowFile(ctx context.Context, file, ref string) ([]byte, error) {
	p := workflowPath(file)
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/contents/%s?ref=%s", c.cfg.Repo, (&url.URL{Path: p}).EscapedPath(), url.QueryEscape(ref)))
	if errors.Is(err, forge.ErrNotFound) {
		return nil, fmt.Errorf("workflow file %s at ref %s: %w", p, ref, forge.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	var out struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Type != "file" {
		return nil, fmt.Errorf("the server did not return the file %s", p)
	}
	if out.Encoding != "base64" {
		return nil, fmt.Errorf("the server gave the file %s with encoding %q, which this side cannot read", p, out.Encoding)
	}
	text, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
	if err != nil {
		return nil, fmt.Errorf("the server gave the file %s in bad base64: %w", p, err)
	}
	return text, nil
}

// WorkflowDispatchRun starts one run with inputs. GitHub answers 204 with no body, so there is
// usually no run address. A 404 is a missing workflow, or a token that cannot see the repository
// or start a run, so the method reads the workflow file to tell the two apart.
func (c *Client) WorkflowDispatchRun(ctx context.Context, d forge.Dispatch) (string, error) {
	payload := map[string]any{"ref": d.Ref}
	if len(d.Inputs) > 0 {
		payload["inputs"] = d.Inputs
	}
	path := fmt.Sprintf("repos/%s/actions/workflows/%s/dispatches", c.cfg.Repo, url.PathEscape(workflowID(d.File)))
	body, err := c.post(ctx, path, payload)
	if errors.Is(err, forge.ErrNotFound) {
		if _, ferr := c.WorkflowFile(ctx, d.File, d.Ref); ferr != nil {
			return "", fmt.Errorf("workflow file %s is not in the repository at ref %s: %w", workflowPath(d.File), d.Ref, forge.ErrNotFound)
		}
		if c.cfg.Token == "" {
			return "", fmt.Errorf("POST %s answered 404 and vcs has no GitHub token. A dispatch needs a token with the actions write scope. Run: vcs auth setup", path)
		}
		return "", fmt.Errorf("POST %s answered 404 but %s exists at ref %s. The token cannot start runs here. It needs the actions write scope (workflow scope for a classic token)", path, workflowPath(d.File), d.Ref)
	}
	if err != nil {
		return "", err
	}
	var out struct {
		HTMLURL string `json:"html_url"`
		RunURL  string `json:"run_url"`
	}
	if len(bytes.TrimSpace(body)) > 0 && json.Unmarshal(body, &out) == nil {
		if out.HTMLURL != "" {
			return out.HTMLURL, nil
		}
		return out.RunURL, nil
	}
	return "", nil
}

// WorkflowDispatch starts one run with no inputs.
func (c *Client) WorkflowDispatch(ctx context.Context, file, ref string) error {
	_, err := c.WorkflowDispatchRun(ctx, forge.Dispatch{File: file, Ref: ref})
	return err
}
