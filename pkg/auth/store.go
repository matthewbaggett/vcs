package auth

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zalando/go-keyring"
)

// Where Save put a token.
const (
	InKeyring = "the system keyring"
	InFile    = "a file that only you can read"
)

// service is the name of each entry of vcs in the keyring. The user of an entry is its key.
const service = "vcs"

// Keyring is the system keyring.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

// OSKeyring is the keyring of the machine, through go-keyring.
type OSKeyring struct{}

// Get reads one entry.
func (OSKeyring) Get(service, user string) (string, error) { return keyring.Get(service, user) }

// Set writes one entry.
func (OSKeyring) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

// Delete removes one entry.
func (OSKeyring) Delete(service, user string) error { return keyring.Delete(service, user) }

var repoRe = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)?$`)

// RepoKey is the key of a token for one repository. The key of a token for a whole host is the
// host alone.
func RepoKey(host, repo string) string { return host + "/" + repo }

// Owner is the owner of an owner/name repository.
func Owner(repo string) string {
	owner, _, _ := strings.Cut(repo, "/")
	return owner
}

// OwnerKey is the key of a token for every repository of the owner of repo.
func OwnerKey(host, repo string) string { return host + "/" + Owner(repo) }

// validKey accepts a host, a host with an owner, or a host with owner/name.
func validKey(key string) bool {
	host, repo, ok := strings.Cut(key, "/")
	return hostRe.MatchString(host) && (!ok || repoRe.MatchString(repo) && !strings.Contains(repo, ".."))
}

func (s *System) tokenPath(key string) string {
	return filepath.Join(s.ConfigDir, "tokens", url.QueryEscape(key))
}

func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// WriteFile keeps the mode of a file that exists, so set it again.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// Save keeps a token in the keyring, or in a private file when the keyring fails. It returns
// where the token went. key is a host, or the RepoKey of a repository.
func (s *System) Save(_ context.Context, key string, tok Secret) (string, error) {
	if !validKey(key) || strings.TrimSpace(tok.Reveal()) == "" {
		return "", errors.New("vcs cannot store a token under this name")
	}
	if s.Keyring != nil && s.Keyring.Set(service, key, tok.Reveal()) == nil {
		if err := os.Remove(s.tokenPath(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return InKeyring, nil
	}
	// An old keyring entry would win over the file.
	if s.Keyring != nil {
		_ = s.Keyring.Delete(service, key)
	}
	if err := writePrivate(s.tokenPath(key), []byte(tok.Reveal()+"\n")); err != nil {
		return "", err
	}
	return InFile, nil
}

// Delete removes a token that Save stored. A missing token is not an error.
func (s *System) Delete(_ context.Context, key string) error {
	if !validKey(key) {
		return nil
	}
	if s.Keyring != nil {
		_ = s.Keyring.Delete(service, key)
	}
	err := os.Remove(s.tokenPath(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *System) fromStore(_ context.Context, key string) (string, string) {
	if s.Keyring != nil {
		if tok, err := s.Keyring.Get(service, key); err == nil && tok != "" {
			return tok, InKeyring
		}
	}
	data, err := os.ReadFile(s.tokenPath(key))
	if err != nil {
		return "", ""
	}
	return string(data), InFile
}
