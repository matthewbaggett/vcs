package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RepoFileName is the file in a checkout that points at the key of the repository. It holds no
// token, and git never commits it.
const RepoFileName = ".vcs-auth.json"

// repoPointer is the content of the file: for each host, the key in the store.
type repoPointer map[string]string

func (s *System) git(ctx context.Context, args ...string) (string, error) {
	out, err := s.Run(ctx, Command{Name: "git", Args: args})
	return strings.TrimSpace(out), err
}

// repoDir returns the main checkout and the git directory that every worktree shares, so one
// file serves all of them.
func (s *System) repoDir(ctx context.Context) (root, common string, err error) {
	common, err = s.git(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err == nil && common == "" {
		err = errors.New("no git directory")
	}
	if err != nil {
		return "", "", err
	}
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common), common, nil
	}
	root, err = s.git(ctx, "rev-parse", "--show-toplevel")
	return root, common, err
}

func readPointer(path string) (repoPointer, error) {
	p := repoPointer{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	return p, nil
}

// repoKey reads the token that this checkout points at for a host. The file can come with a
// copy of a repository that a stranger made, so it counts only when its key is the key of this
// very host and repository.
func (s *System) repoKey(ctx context.Context, host, repo string) (Found, bool) {
	key := RepoKey(host, repo)
	if !strings.Contains(repo, "/") || !validKey(key) {
		return Found{}, false
	}
	root, _, err := s.repoDir(ctx)
	if err != nil {
		return Found{}, false
	}
	p, err := readPointer(filepath.Join(root, RepoFileName))
	if err != nil || p[host] != key {
		return Found{}, false
	}
	tok, detail := s.fromStore(ctx, key)
	return found(SourceRepo, detail, tok)
}

// PointRepo writes the file that points this checkout at the key of the repository. It first
// makes sure that git ignores the file. An empty repo removes the entry of the host.
func (s *System) PointRepo(ctx context.Context, host, repo string) error {
	root, common, err := s.repoDir(ctx)
	if err != nil {
		return fmt.Errorf("this is not a git checkout: %w", err)
	}
	path := filepath.Join(root, RepoFileName)
	p, err := readPointer(path)
	if err != nil {
		return err
	}
	if repo == "" {
		if _, ok := p[host]; !ok {
			return nil
		}
		delete(p, host)
		if len(p) == 0 {
			return os.Remove(path)
		}
	} else {
		if !strings.Contains(repo, "/") || !validKey(RepoKey(host, repo)) {
			return errors.New("vcs cannot store a token under this name")
		}
		if err := s.ignore(ctx, root, common); err != nil {
			return err
		}
		p[host] = RepoKey(host, repo)
	}
	data, _ := json.MarshalIndent(p, "", "  ")
	return writePrivate(path, append(data, '\n'))
}

// ignore makes git ignore the file. It writes to info/exclude, which git never commits.
func (s *System) ignore(ctx context.Context, root, common string) error {
	check := func() error {
		_, err := s.git(ctx, "-C", root, "check-ignore", "--quiet", RepoFileName)
		return err
	}
	if check() == nil {
		return nil
	}
	exclude := filepath.Join(common, "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(exclude, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString("\n/" + RepoFileName + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if check() != nil {
		return fmt.Errorf("git does not ignore %s, so vcs does not write it", RepoFileName)
	}
	return nil
}
