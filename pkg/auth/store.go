package auth

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Where Save put a token.
const (
	InKeyring = "the system keyring"
	InFile    = "a file that only you can read"
)

// tokenRe is the shape of a token that the keyring call of macOS can carry without quotes.
var tokenRe = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]+$`)

func (s *System) tokenPath(host string) string {
	return filepath.Join(s.ConfigDir, "tokens", strings.ReplaceAll(host, ":", "_"))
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

// Save keeps a pasted token in the keyring, or in a private file when the keyring fails. It
// returns where the token went.
func (s *System) Save(ctx context.Context, host string, tok Secret) (string, error) {
	if !hostRe.MatchString(host) || !tokenRe.MatchString(tok.Reveal()) {
		return "", errors.New("the host or the token holds a character that vcs cannot store")
	}
	if s.keyringPut(ctx, host, tok) {
		if err := os.Remove(s.tokenPath(host)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return InKeyring, nil
	}
	// An old keyring entry would win over the file.
	s.keyringDelete(ctx, host)
	if err := writePrivate(s.tokenPath(host), []byte(tok.Reveal()+"\n")); err != nil {
		return "", err
	}
	return InFile, nil
}

// Delete removes a token that Save stored. A missing token is not an error.
func (s *System) Delete(ctx context.Context, host string) error {
	if !hostRe.MatchString(host) {
		return nil
	}
	s.keyringDelete(ctx, host)
	err := os.Remove(s.tokenPath(host))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *System) fromStore(ctx context.Context, host string) (string, string) {
	if tok := s.keyringGet(ctx, host); tok != "" {
		return tok, InKeyring
	}
	data, err := os.ReadFile(s.tokenPath(host))
	if err != nil {
		return "", ""
	}
	return string(data), InFile
}

func (s *System) keyringGet(ctx context.Context, host string) string {
	var c Command
	switch s.GOOS {
	case "linux":
		c = Command{Name: "secret-tool", Args: []string{"lookup", "service", "vcs", "username", host}}
	case "darwin":
		c = Command{Name: "security", Args: []string{"find-generic-password", "-s", "vcs", "-a", host, "-w"}}
	default:
		return ""
	}
	out, err := s.Run(ctx, c)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// keyringPut stores a token. The value goes on stdin. It reads the entry back, because
// `security -i` can fail and still exit 0.
func (s *System) keyringPut(ctx context.Context, host string, tok Secret) bool {
	var c Command
	switch s.GOOS {
	case "linux":
		c = Command{Name: "secret-tool", Args: []string{"store", "--label=vcs token for " + host, "service", "vcs", "username", host}, Stdin: tok.Reveal()}
	case "darwin":
		c = Command{Name: "security", Args: []string{"-i"}, Stdin: "add-generic-password -U -s vcs -a " + host + " -w " + tok.Reveal() + "\n"}
	default:
		return false
	}
	if _, err := s.Run(ctx, c); err != nil {
		return false
	}
	return s.keyringGet(ctx, host) == tok.Reveal()
}

func (s *System) keyringDelete(ctx context.Context, host string) {
	switch s.GOOS {
	case "linux":
		_, _ = s.Run(ctx, Command{Name: "secret-tool", Args: []string{"clear", "service", "vcs", "username", host}})
	case "darwin":
		_, _ = s.Run(ctx, Command{Name: "security", Args: []string{"delete-generic-password", "-s", "vcs", "-a", host}})
	}
}
