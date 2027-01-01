package github

// GitHub records dependencies between issues only, so this driver has no Dependencies call.

import (
	"context"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// PRFiles names the files that a pull request changes.
func (c *Client) PRFiles(ctx context.Context, n int) ([]string, error) {
	return forge.FilesOf(ctx, c.get, c.cfg.Repo, n, "per_page")
}

// PRCommits names the commits of a pull request.
func (c *Client) PRCommits(ctx context.Context, n int) ([]string, error) {
	return forge.CommitsOf(ctx, c.get, c.cfg.Repo, n, "per_page")
}
