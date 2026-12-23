// Package auth finds the token of a forge on this machine, tests it, and remembers where it
// came from. It never prints a token and never puts one in a command argument.
package auth

import (
	"context"
	"encoding/base64"
	"encoding/hex"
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
	GOOS      string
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

// Find returns each token that the machine holds for a host, in source order. A token that two
// sources hold appears once, under the first.
func (s *System) Find(ctx context.Context, kind forge.Kind, host string) []Found {
	var out []Found
	seen := map[Secret]bool{}
	for _, src := range sources {
		f, ok := s.Lookup(ctx, kind, host, src)
		if ok && !seen[f.Token] {
			seen[f.Token] = true
			out = append(out, f)
		}
	}
	return out
}

// Lookup reads one source. It reports false when the source holds nothing for the host.
func (s *System) Lookup(ctx context.Context, kind forge.Kind, host, source string) (Found, bool) {
	if !hostRe.MatchString(host) {
		return Found{}, false
	}
	var tok, detail string
	switch source {
	case SourceEnv:
		tok, detail = s.fromEnv(kind)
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
			tok, detail = s.fromGH(ctx, host)
		}
	case SourceGit:
		tok, detail = s.fromGit(ctx, host), "git credential helper"
	}
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.ContainsAny(tok, " \t\r\n") {
		return Found{}, false
	}
	return Found{Source: source, Detail: detail, Token: Secret(tok)}, true
}

// fromEnv reads the variables of one kind of forge. A GitHub variable never goes to a Forgejo
// host, and the other way.
func (s *System) fromEnv(kind forge.Kind) (tok, detail string) {
	names := []string{"VCS_TOKEN"}
	if isGitHub(kind) {
		names = []string{"GITHUB_TOKEN", "GH_TOKEN"}
	}
	for _, n := range names {
		if v := s.Getenv(n); v != "" {
			return v, n
		}
	}
	if !isGitHub(kind) {
		if p := s.Getenv("FORGEJO_TOKEN_FILE"); p != "" {
			if data, err := os.ReadFile(p); err == nil {
				return string(data), "FORGEJO_TOKEN_FILE"
			}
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
func (s *System) fromGH(ctx context.Context, host string) (string, string) {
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
	// gh keeps one entry for each account, so ask for the active one first. The search by
	// service alone can return the entry of any account.
	var out string
	if h.User != "" {
		out = s.ghKeyring(ctx, host, h.User)
	}
	if out == "" {
		out = s.ghKeyring(ctx, host, "")
	}
	return decodeKeyring(out), "gh keyring entry"
}

// ghKeyring reads one keyring entry of gh. An empty user takes any account.
func (s *System) ghKeyring(ctx context.Context, host, user string) string {
	c := Command{Name: "secret-tool", Args: []string{"lookup", "service", "gh:" + host}}
	by := []string{"username", user}
	switch s.GOOS {
	case "linux":
	case "darwin":
		c = Command{Name: "security", Args: []string{"find-generic-password", "-s", "gh:" + host, "-w"}}
		by = []string{"-a", user}
	default:
		return ""
	}
	if user != "" {
		c.Args = append(c.Args, by...)
	}
	out, err := s.Run(ctx, c)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// decodeKeyring removes the wrapping that the keyring module of gh adds on macOS.
func decodeKeyring(v string) string {
	if rest, ok := strings.CutPrefix(v, "go-keyring-base64:"); ok {
		b, err := base64.StdEncoding.DecodeString(rest)
		if err != nil {
			return ""
		}
		return string(b)
	}
	if rest, ok := strings.CutPrefix(v, "go-keyring-encoded:"); ok {
		b, err := hex.DecodeString(rest)
		if err != nil {
			return ""
		}
		return string(b)
	}
	return v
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

// Record names the source that setup chose for each host. It holds no token.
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

// Current returns the token that a verb uses for a host: the environment, then the recorded
// source, then the tea config. It reports false when there is none.
func (s *System) Current(ctx context.Context, kind forge.Kind, host string) (Found, bool) {
	if f, ok := s.Lookup(ctx, kind, host, SourceEnv); ok {
		return f, true
	}
	if r, err := s.Records(); err == nil && r[host] != "" && r[host] != SourceEnv {
		if f, ok := s.Lookup(ctx, kind, host, r[host]); ok {
			return f, true
		}
	}
	return s.Lookup(ctx, kind, host, SourceTea)
}
