package forge

// These calls give the merge order what the list of pull requests does not hold.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// PRContents is the optional interface of a driver that names the files and the commits of a
// pull request.
type PRContents interface {
	PRFiles(ctx context.Context, n int) ([]string, error)
	PRCommits(ctx context.Context, n int) ([]string, error)
}

// DependencyLister is the optional interface of a driver that reads the dependencies that the
// forge records. It gives the numbers of the same repository only.
type DependencyLister interface {
	Dependencies(ctx context.Context, n int) ([]int, error)
}

// fieldOf reads each page of a list and takes one text field of each row.
func fieldOf(ctx context.Context, get Getter, path, limitKey, field string) ([]string, error) {
	rows, err := pageAll(ctx, get, path, limitKey)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, raw := range rows {
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, fmt.Errorf("the server did not return a list for %s", path)
		}
		if s, ok := row[field].(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// FilesOf names the files that a pull request changes.
func FilesOf(ctx context.Context, get Getter, repo string, n int, limitKey string) ([]string, error) {
	return fieldOf(ctx, get, fmt.Sprintf("repos/%s/pulls/%d/files", repo, n), limitKey, "filename")
}

// CommitsOf names the commits of a pull request.
func CommitsOf(ctx context.Context, get Getter, repo string, n int, limitKey string) ([]string, error) {
	return fieldOf(ctx, get, fmt.Sprintf("repos/%s/pulls/%d/commits", repo, n), limitKey, "sha")
}

// DependenciesOf reads the numbers that an issue or a pull request depends on, on Forgejo and
// Gitea. A repository with dependencies turned off has none.
func DependenciesOf(ctx context.Context, get Getter, repo string, n int) ([]int, error) {
	path := fmt.Sprintf("repos/%s/issues/%d/dependencies", repo, n)
	rows, err := pageAll(ctx, get, path, "limit")
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []int
	for _, raw := range rows {
		var row struct {
			Number     int `json:"number"`
			Repository struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, fmt.Errorf("the server did not return a list for %s", path)
		}
		if row.Repository.FullName == "" || row.Repository.FullName == repo {
			out = append(out, row.Number)
		}
	}
	return out, nil
}
