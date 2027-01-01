package forgejo

import (
	"context"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// PRFiles names the files that a pull request changes.
func (c *Client) PRFiles(ctx context.Context, n int) ([]string, error) {
	return forge.FilesOf(ctx, c.get, c.cfg.Repo, n, "limit")
}

// PRCommits names the commits of a pull request.
func (c *Client) PRCommits(ctx context.Context, n int) ([]string, error) {
	return forge.CommitsOf(ctx, c.get, c.cfg.Repo, n, "limit")
}

// Dependencies reads the numbers that a pull request depends on.
func (c *Client) Dependencies(ctx context.Context, n int) ([]int, error) {
	return forge.DependenciesOf(ctx, c.get, c.cfg.Repo, n)
}
