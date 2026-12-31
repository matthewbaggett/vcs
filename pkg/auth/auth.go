// Package auth finds the token of a forge on this machine, tests it, and remembers where it
// came from. It never prints a token and never puts one in a command argument.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// Secret is a token. It formats as stars, so a log or an error never holds the value.
type Secret string

// String hides the value.
func (s Secret) String() string { return "***" }

// GoString hides the value from %#v.
func (s Secret) GoString() string { return "***" }

// MarshalJSON hides the value.
func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"***"`), nil }

// Reveal returns the value, for a request header or a store.
func (s Secret) Reveal() string { return string(s) }

// The sources of a token, in the order that setup looks in them.
const (
	SourceEnv   = "env"
	SourceRepo  = "repo"
	SourceOwner = "owner"
	SourceStore = "store"
	SourceTea   = "tea"
	SourceFJ    = "fj"
	SourceGH    = "gh"
	SourceGit   = "git"
)

var sources = []string{SourceEnv, SourceStore, SourceTea, SourceFJ, SourceGH, SourceGit}

// Found is one token that a source holds for a host.
type Found struct {
	Source string
	// Detail names the variable or the file. It never holds a value of a token.
	Detail string
	Token  Secret
}

// Command is one outside program call. The token goes on Stdin, never in Args.
type Command struct {
	Name  string
	Args  []string
	Env   []string // added to the environment of the process
	Stdin string
}

// System is everything that the package takes from the machine. A test fills it with fixtures.
type System struct {
	Getenv    func(string) string
	Home      string
	ConfigDir string
	// Keyring is the system keyring. A nil value leaves only the key file.
	Keyring Keyring
	// KeyDir holds the key file of the vault. Empty takes the data directory of the user.
	KeyDir string
	// Run runs a program and returns its standard output. An error means it failed.
	Run func(ctx context.Context, c Command) (string, error)
}

// Exec runs a command for real.
func Exec(ctx context.Context, c Command) (string, error) {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Env = append(os.Environ(), c.Env...)
	cmd.Stdin = strings.NewReader(c.Stdin)
	out, err := cmd.Output()
	return string(out), err
}

var hostRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*(:[0-9]+)?$`)

func isGitHub(kind forge.Kind) bool { return kind == forge.KindGitHub }

// Find returns each token that the machine holds for a host, in source order: the environment,
// then the keys of this repository and of its owner, then each source of the host. A token that two sources hold
// appears once, under the first.
func (s *System) Find(ctx context.Context, kind forge.Kind, host, repo string) []Found {
	var out []Found
	seen := map[Secret]bool{}
	add := func(f Found, ok bool) {
		if ok && !seen[f.Token] {
			seen[f.Token] = true
			out = append(out, f)
		}
	}
	for _, src := range sources {
		add(s.lookup(ctx, kind, host, repo, src))
		if src == SourceEnv {
			add(s.repoKey(ctx, host, repo))
			add(s.ownerKey(ctx, host, repo))
		}
	}
	return out
}

// Lookup reads one source. It reports false when the source holds nothing for the host.
func (s *System) Lookup(ctx context.Context, kind forge.Kind, host, source string) (Found, bool) {
	return s.lookup(ctx, kind, host, "", source)
}

// lookup is Lookup for a repository, whose stored key can make the server a chosen one.
func (s *System) lookup(ctx context.Context, kind forge.Kind, host, repo, source string) (Found, bool) {
	if !hostRe.MatchString(host) {
		return Found{}, false
	}
	var tok, detail string
	switch source {
	case SourceEnv:
		tok, detail = s.fromEnv(ctx, kind, host, repo)
	case SourceStore:
		tok, detail = s.fromStore(ctx, host)
	case SourceTea:
		if !isGitHub(kind) {
			// Only the named login of FORGEJO_TEA_LOGIN passes through. The token variables
			// belong to the env source.
			tok, detail = forge.ForgejoToken(func(k string) string {
				if k == "FORGEJO_TEA_LOGIN" {
					return s.Getenv(k)
				}
				return ""
			}, host), "tea config"
		}
	case SourceFJ:
		if !isGitHub(kind) {
			tok, detail = s.fromFJ(host)
		}
	case SourceGH:
		if isGitHub(kind) {
			tok, detail = s.fromGH(host)
		}
	case SourceGit:
		tok, detail = s.fromGit(ctx, host), "git credential helper"
	}
	return found(source, detail, tok)
}

// found checks the shape of one value that a source gave.
func found(source, detail, tok string) (Found, bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.ContainsAny(tok, " \t\r\n") {
		return Found{}, false
	}
	return Found{Source: source, Detail: detail, Token: Secret(tok)}, true
}

// fromEnv reads the variables of one kind of forge. A GitHub variable never goes to a Forgejo
// host, and the other way. VCS_TOKEN and FORGEJO_TOKEN_FILE name no host, so they go to a chosen
// one only.
func (s *System) fromEnv(ctx context.Context, kind forge.Kind, host, repo string) (tok, detail string) {
	if isGitHub(kind) {
		for _, n := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
			if v := s.Getenv(n); v != "" {
				return v, n
			}
		}
		return "", ""
	}
	tok, detail = s.envToken()
	if tok != "" && !s.Chosen(ctx, host, repo) {
		return "", ""
	}
	return tok, detail
}

// envToken is the Forgejo and Gitea token of the environment, for any server.
func (s *System) envToken() (tok, detail string) {
	if v := s.Getenv("VCS_TOKEN"); v != "" {
		return v, "VCS_TOKEN"
	}
	if p := s.Getenv("FORGEJO_TOKEN_FILE"); p != "" {
		if data, err := os.ReadFile(p); err == nil {
			return string(data), "FORGEJO_TOKEN_FILE"
		}
	}
	return "", ""
}

func (s *System) fromFJ(host string) (string, string) {
	dir := s.Getenv("XDG_DATA_HOME")
	if dir == "" {
		dir = filepath.Join(s.Home, ".local", "share")
	}
	path := filepath.Join(dir, "forgejo-cli", "keys.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	var keys struct {
		Hosts map[string]struct {
			Token string `json:"token"`
		} `json:"hosts"`
	}
	if json.Unmarshal(data, &keys) != nil {
		return "", ""
	}
	return keys.Hosts[host].Token, path
}

// fromGH reads hosts.yml of gh, and then the keyring entry that gh makes. It never runs gh.
func (s *System) fromGH(host string) (string, string) {
	dir := s.Getenv("GH_CONFIG_DIR")
	if dir == "" {
		base := s.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			base = filepath.Join(s.Home, ".config")
		}
		dir = filepath.Join(base, "gh")
	}
	path := filepath.Join(dir, "hosts.yml")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	var hosts map[string]struct {
		Token string `yaml:"oauth_token"`
		User  string `yaml:"user"`
	}
	if yaml.Unmarshal(data, &hosts) != nil {
		return "", ""
	}
	h, ok := hosts[host]
	if !ok {
		return "", ""
	}
	if h.Token != "" {
		return h.Token, path
	}
	if s.Keyring == nil {
		return "", ""
	}
	// gh keeps one entry for each account, and the active one under an empty user too. Ask for
	// the account that hosts.yml names, so another account never answers.
	for _, user := range []string{h.User, ""} {
		if v, err := s.Keyring.Get("gh:"+host, user); err == nil && v != "" {
			return v, "gh keyring entry"
		}
	}
	return "", ""
}

// fromGit asks the credential helpers of git. Every prompt is off, so it never waits for a person.
func (s *System) fromGit(ctx context.Context, host string) string {
	out, err := s.Run(ctx, Command{
		Name:  "git",
		Args:  []string{"credential", "fill"},
		Env:   []string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true", "SSH_ASKPASS=true", "GCM_INTERACTIVE=never"},
		Stdin: "protocol=https\nhost=" + host + "\n\n",
	})
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, "password="); ok {
			return v
		}
	}
	return ""
}

// Record names each host whose token setup stored, with the source it came from. It holds no
// token.
type Record map[string]string

func (s *System) recordPath() string { return filepath.Join(s.ConfigDir, "auth.json") }

// Records reads the choices of setup. A missing file is an empty record.
func (s *System) Records() (Record, error) {
	data, err := os.ReadFile(s.recordPath())
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	r := Record{}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", s.recordPath(), err)
	}
	return r, nil
}

// Remember records the source of a host. An empty source removes the entry.
func (s *System) Remember(host, source string) error {
	r, err := s.Records()
	if err != nil {
		return err
	}
	if source == "" {
		delete(r, host)
	} else {
		r[host] = source
	}
	data, _ := json.MarshalIndent(r, "", "  ")
	return writePrivate(s.recordPath(), append(data, '\n'))
}

// ownerKey reads the key that setup stored for every repository of an owner.
func (s *System) ownerKey(ctx context.Context, host, repo string) (Found, bool) {
	key := OwnerKey(host, repo)
	if !strings.Contains(repo, "/") || !validKey(key) {
		return Found{}, false
	}
	if r, err := s.Records(); err != nil || r[key] == "" {
		return Found{}, false
	}
	tok, detail := s.fromStore(ctx, key)
	return found(SourceOwner, detail, tok)
}

// Current returns the token that a verb uses for a host and a repository: the environment, then
// the key of the repository, then the key of its owner, then the stored key of the host, then
// the tea config, or on GitHub the token of gh. It reports false when there is none.
func (s *System) Current(ctx context.Context, kind forge.Kind, host, repo string) (Found, bool) {
	if f, ok := s.lookup(ctx, kind, host, repo, SourceEnv); ok {
		return f, true
	}
	if f, ok := s.repoKey(ctx, host, repo); ok {
		return f, true
	}
	if f, ok := s.ownerKey(ctx, host, repo); ok {
		return f, true
	}
	if r, err := s.Records(); err == nil && r[host] != "" {
		if f, ok := s.Lookup(ctx, kind, host, SourceStore); ok {
			return f, true
		}
	}
	if isGitHub(kind) {
		return s.Lookup(ctx, kind, host, SourceGH)
	}
	return s.Lookup(ctx, kind, host, SourceTea)
}
