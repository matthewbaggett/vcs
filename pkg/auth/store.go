package auth

import (
	"context"
	"errors"
	"fmt"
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

// ErrNoKeyring means that no keyring took the token. The error around it says why.
var ErrNoKeyring = errors.New("no system keyring answered")

// Save keeps a token in the keyring, or in a private file when the keyring fails. It returns
// where the token went. key is a host, or the RepoKey of a repository. A caller that must ask
// before it writes a file calls SaveKeyring, then SaveFile.
func (s *System) Save(ctx context.Context, key string, tok Secret) (string, error) {
	err := s.SaveKeyring(ctx, key, tok)
	switch {
	case err == nil:
		return InKeyring, nil
	case !errors.Is(err, ErrNoKeyring):
		return "", err
	}
	if err := s.SaveFile(ctx, key, tok); err != nil {
		return "", err
	}
	return InFile, nil
}

func storable(key string, tok Secret) error {
	if !validKey(key) || strings.TrimSpace(tok.Reveal()) == "" {
		return errors.New("vcs cannot store a token under this name")
	}
	return nil
}

// SaveKeyring keeps a token in the keyring, and deletes the file that held it before. It
// writes no file.
func (s *System) SaveKeyring(_ context.Context, key string, tok Secret) error {
	if err := storable(key, tok); err != nil {
		return err
	}
	if s.Keyring == nil {
		return fmt.Errorf("%w: this build has none", ErrNoKeyring)
	}
	if err := s.Keyring.Set(service, key, tok.Reveal()); err != nil {
		return fmt.Errorf("%w: %w", ErrNoKeyring, err)
	}
	if err := os.Remove(s.tokenPath(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// SaveFile keeps a token in a file that only the owner can read. The file has no encryption.
func (s *System) SaveFile(_ context.Context, key string, tok Secret) error {
	if err := storable(key, tok); err != nil {
		return err
	}
	// An old keyring entry would win over the file.
	if s.Keyring != nil {
		_ = s.Keyring.Delete(service, key)
	}
	return writePrivate(s.tokenPath(key), []byte(tok.Reveal()+"\n"))
}

// Place says where the token of a key is: InKeyring, or the path of its file. It is empty when
// vcs holds no token under the key.
func (s *System) Place(ctx context.Context, key string) string {
	switch _, where := s.fromStore(ctx, key); where {
	case InFile:
		return s.tokenPath(key)
	default:
		return where
	}
}

// SecretFiles lists each file of vcs that holds a secret as readable text: the token files and
// the web session files.
func (s *System) SecretFiles() []string {
	tokens, _ := filepath.Glob(filepath.Join(s.ConfigDir, "tokens", "*"))
	sessions, _ := filepath.Glob(filepath.Join(s.ConfigDir, "session.*.json"))
	return append(tokens, sessions...)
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

// TokenFile is where the token of a key goes when no keyring takes it.
func (s *System) TokenFile(key string) string { return s.tokenPath(key) }
