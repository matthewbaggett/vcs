package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

// Where a token is.
const (
	InKeyring = "the system keyring"
	// InVault is the encrypted file of vcs, whose key can be in a file.
	InVault = "the vault"
	// InOldFile is a readable file that an earlier vcs wrote.
	InOldFile = "an old file"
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

// ErrKeyringOff means that this process must not touch the keyring of the machine.
var ErrKeyringOff = errors.New("the keyring is off")

// keyringOff keeps a test away from the keyring of the person who runs it. A test binary is off
// unless VCS_KEYRING_TEST=1, which TestRealKeyring needs on a D-Bus session of its own. A test
// that starts a built vcs sets VCS_NO_KEYRING, because that binary is not a test binary. An empty
// environment is no guard: the session bus has a default address.
func keyringOff() error {
	if os.Getenv("VCS_NO_KEYRING") != "" || (testing.Testing() && os.Getenv("VCS_KEYRING_TEST") != "1") {
		return ErrKeyringOff
	}
	return nil
}

// Get reads one entry.
func (OSKeyring) Get(service, user string) (string, error) {
	if err := keyringOff(); err != nil {
		return "", err
	}
	return keyring.Get(service, user)
}

// Set writes one entry.
func (OSKeyring) Set(service, user, secret string) error {
	if err := keyringOff(); err != nil {
		return err
	}
	return keyring.Set(service, user, secret)
}

// Delete removes one entry.
func (OSKeyring) Delete(service, user string) error {
	if err := keyringOff(); err != nil {
		return err
	}
	return keyring.Delete(service, user)
}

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

// Vault is the one encrypted file that holds the secrets of vcs.
func (s *System) Vault() *vault.Vault {
	keys := s.KeyDir
	if keys == "" {
		keys = vault.DefaultKeyDir(s.Getenv, s.Home)
	}
	return &vault.Vault{Dir: s.ConfigDir, KeyDir: keys, Ring: s.Keyring}
}

// ErrNoKeyring means that no keyring can hold the key of the vault. The error around it says
// why.
var ErrNoKeyring = vault.ErrNoKeyring

// Save keeps a token in the vault. The key of the vault is in the keyring, or in a key file
// when the keyring fails. It returns where the key is. key is a host, or the RepoKey of a
// repository. A caller that must ask before it writes a key file calls SaveKeyring, then
// SaveWithKeyFile.
func (s *System) Save(ctx context.Context, key string, tok Secret) (string, error) {
	err := s.SaveKeyring(ctx, key, tok)
	if errors.Is(err, ErrNoKeyring) {
		err = s.SaveWithKeyFile(ctx, key, tok)
	}
	if err != nil {
		return "", err
	}
	return s.Vault().KeyPlace(), nil
}

func storable(key string, tok Secret) error {
	if !validKey(key) || strings.TrimSpace(tok.Reveal()) == "" {
		return errors.New("vcs cannot store a token under this name")
	}
	return nil
}

// dropKeyringToken deletes the keyring entry that an earlier vcs kept a token in. It would
// win over the vault.
func (s *System) dropKeyringToken(key string) {
	if s.Keyring != nil {
		_ = s.Keyring.Delete(service, key)
	}
}

// SaveKeyring keeps a token in the vault, only when the keyring holds the key of the vault. A
// vault whose key is in a file moves its key to the keyring first, when one answers.
func (s *System) SaveKeyring(_ context.Context, key string, tok Secret) error {
	if err := storable(key, tok); err != nil {
		return err
	}
	v := s.Vault()
	if err := v.Promote(); err != nil {
		return err
	}
	if err := v.Put(vault.TokenEntry(key), strings.TrimSpace(tok.Reveal()), false); err != nil {
		return err
	}
	s.dropKeyringToken(key)
	return nil
}

// SaveWithKeyFile keeps a token in the vault, and lets the key of a new vault go to a file.
func (s *System) SaveWithKeyFile(_ context.Context, key string, tok Secret) error {
	if err := storable(key, tok); err != nil {
		return err
	}
	if err := s.Vault().Put(vault.TokenEntry(key), strings.TrimSpace(tok.Reveal()), true); err != nil {
		return err
	}
	s.dropKeyringToken(key)
	return nil
}

// Place says where the token of a key is: InKeyring, or InVault. It is empty when vcs holds
// no token under the key.
func (s *System) Place(ctx context.Context, key string) string {
	_, where := s.fromStore(ctx, key)
	return where
}

// Delete removes a token that Save stored. A missing token is not an error.
func (s *System) Delete(_ context.Context, key string) error {
	if !validKey(key) {
		return nil
	}
	s.dropKeyringToken(key)
	return s.Vault().Delete(vault.TokenEntry(key))
}

// fromStore reads a token that vcs holds. It moves nothing: an earlier vcs on the same machine
// reads only its own keyring entry and its old file. SaveKeyring moves the token.
func (s *System) fromStore(_ context.Context, key string) (string, string) {
	if s.Keyring != nil {
		if tok, err := s.Keyring.Get(service, key); err == nil && tok != "" {
			return tok, InKeyring
		}
	}
	v := s.Vault()
	name := vault.TokenEntry(key)
	// A vault that does not open gives nothing here. vcs auth status says why.
	tok, ok, _ := v.Get(name)
	switch {
	case !ok:
		return "", ""
	case v.OldFile(name) != "":
		return tok, InOldFile
	}
	return tok, InVault
}
