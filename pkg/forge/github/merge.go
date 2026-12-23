package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

var _ forge.PRMerger = (*Client)(nil)

// PRMerge merges a pull request. A refused merge says when someone merged the pull request
// before. With DeleteBranch it deletes the head branch, but never the branch of a
// fork. If a branch stays after a merge, PRMerge returns a BranchKept error.
func (c *Client) PRMerge(ctx context.Context, n int, in forge.PRMerge) error {
	method := in.Method
	switch method {
	case "":
		method = "merge"
	case "merge", "rebase", "squash":
	default:
		return fmt.Errorf("GitHub has no merge method %q. It takes merge, rebase, or squash", method)
	}
	path := fmt.Sprintf("repos/%s/pulls/%d", c.cfg.Repo, n)
	// Read the head first, so a failed read stops before the merge.
	var head prHead
	if in.DeleteBranch {
		pr, err := c.prHead(ctx, path)
		if err != nil {
			return err
		}
		head = pr.Head
	}
	_, err := c.send(ctx, http.MethodPut, c.cfg.BaseURL+"/"+path+"/merge", map[string]string{"merge_method": method})
	if err != nil {
		if pr, readErr := c.prHead(ctx, path); readErr == nil && pr.Merged {
			return fmt.Errorf("pull request %d is merged already", n)
		}
		return err
	}
	if !in.DeleteBranch {
		return nil
	}
	return c.deleteHead(ctx, head)
}

type prHead struct {
	Ref  string `json:"ref"`
	Repo *struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}

type mergeState struct {
	Merged bool   `json:"merged"`
	Head   prHead `json:"head"`
}

func (c *Client) prHead(ctx context.Context, path string) (mergeState, error) {
	var pr mergeState
	body, err := c.get(ctx, path)
	if err != nil {
		return pr, err
	}
	if err := json.Unmarshal(body, &pr); err != nil || pr.Head.Ref == "" {
		return pr, fmt.Errorf("the server did not return the head branch of %s", path)
	}
	return pr, nil
}

func (c *Client) deleteHead(ctx context.Context, head prHead) error {
	// A nil repository is a fork that someone deleted.
	if head.Repo == nil || !strings.EqualFold(head.Repo.FullName, c.cfg.Repo) {
		return &forge.BranchKept{Branch: head.Ref, Why: "it is in a fork"}
	}
	parts := strings.Split(head.Ref, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	_, err := c.send(ctx, http.MethodDelete, c.cfg.BaseURL+"/repos/"+c.cfg.Repo+"/git/refs/heads/"+strings.Join(parts, "/"), nil)
	var fe *forge.Error
	// GitHub can delete the branch itself at the merge. Then the delete call finds no branch, and that is fine.
	if err == nil || errors.As(err, &fe) && strings.Contains(fe.Message(), "Reference does not exist") {
		return nil
	}
	return &forge.BranchKept{Branch: head.Ref, Why: err.Error()}
}
