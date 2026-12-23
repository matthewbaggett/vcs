// Package update finds a newer release of vcs, tells the person, and can replace the binary.
//
// A command never waits for the network. It reads the answer that an earlier check kept, and
// once a day it starts a second process that asks again.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DefaultAPI is the one address that a check reads: the public releases that mise reads too.
const DefaultAPI = "https://api.github.com/repos/matthewbaggett/vcs/releases/latest"

// OffVariable turns the daily check off when it holds any value.
const OffVariable = "VCS_NO_UPDATE_CHECK"

const (
	day     = 24 * time.Hour
	maxSize = 200 << 20
)

// Updater is one binary and the places that keep its answers.
type Updater struct {
	Version   string // the tag of this binary
	Self      string // the path of this binary
	CacheDir  string // keeps the newest release and the time of the check
	ConfigDir string // keeps the settings of the person
	API       string // empty takes DefaultAPI
	HTTP      *http.Client
	Now       func() time.Time
	GOOS      string // empty takes the system of this binary
	GOARCH    string // empty takes the chip of this binary
}

// Settings are what the person chose. The daily check is on, and the automatic update is off,
// until the person says otherwise.
type Settings struct {
	NoCheck bool `json:"no_check,omitempty"`
	Auto    bool `json:"auto,omitempty"`
}

type state struct {
	Checked     time.Time `json:"checked"`
	Noticed     time.Time `json:"noticed"`
	Latest      string    `json:"latest,omitempty"`
	UpdatedFrom string    `json:"updated_from,omitempty"`
}

func (u *Updater) now() time.Time {
	if u.Now != nil {
		return u.Now()
	}
	return time.Now()
}

func (u *Updater) settingsPath() string { return filepath.Join(u.ConfigDir, "update.json") }

func (u *Updater) statePath() string { return filepath.Join(u.CacheDir, "update.json") }

// Settings reads the choices of the person. A missing file gives the defaults.
func (u *Updater) Settings() Settings {
	var s Settings
	read(u.settingsPath(), &s)
	return s
}

// SaveSettings keeps the choices of the person.
func (u *Updater) SaveSettings(s Settings) error { return write(u.settingsPath(), s) }

func read(path string, v any) {
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func write(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// parse reads a release tag such as v0.0.15. A development build has no such tag.
func parse(tag string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Newer reports whether latest is a later release than current. A tag that is not a release
// gives false.
func Newer(latest, current string) bool {
	l, okL := parse(latest)
	c, okC := parse(current)
	if !okL || !okC {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// Released reports whether this binary is a release.
func (u *Updater) Released() bool {
	_, ok := parse(u.Version)
	return ok
}

// Enabled reports whether this run can look for a release. It is off in CI, inside a git
// script, where no person reads standard error, and for a development build.
func (u *Updater) Enabled(getenv func(string) string, stderrIsTerminal bool) bool {
	for _, k := range []string{OffVariable, "CI", "GITHUB_ACTIONS", "FORGEJO_ACTIONS", "GITEA_ACTIONS", "GIT_DIR", "GIT_EXEC_PATH", "GIT_INDEX_FILE"} {
		if getenv(k) != "" {
			return false
		}
	}
	return stderrIsTerminal && u.Released() && !u.Settings().NoCheck
}

// Daily is the part of a run that the person sees. It returns the notice to print, or "", and
// whether to start a new check. It reads files only.
func (u *Updater) Daily() (notice string, check bool) {
	var s state
	read(u.statePath(), &s)
	was, now := s, u.now()
	switch {
	case s.UpdatedFrom != "" && s.Latest == u.Version:
		notice = fmt.Sprintf("vcs updated itself from %s to %s.", s.UpdatedFrom, u.Version)
		s.UpdatedFrom = ""
	case Newer(s.Latest, u.Version) && now.Sub(s.Noticed) >= day:
		notice = fmt.Sprintf("vcs %s is out. You have %s. To update, run: %s", s.Latest, u.Version, u.Command())
		s.Noticed = now
	}
	if now.Sub(s.Checked) >= day {
		check, s.Checked = true, now
	}
	// With no place to keep the time, a check would start on each run.
	if s != was && write(u.statePath(), s) != nil {
		check = false
	}
	return notice, check
}

// Background is the daily check. It keeps the answer, and it replaces the binary when the
// person turned the automatic update on.
func (u *Updater) Background(ctx context.Context) {
	rel, err := u.Latest(ctx)
	if err != nil {
		return
	}
	var s state
	read(u.statePath(), &s)
	s.Latest = rel.Tag
	if u.Settings().Auto && Newer(rel.Tag, u.Version) && u.Manager() == "" && u.Writable() {
		if u.Apply(ctx, rel) == nil {
			s.UpdatedFrom = u.Version
		}
	}
	_ = write(u.statePath(), s)
}

// Release is one published release.
type Release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (u *Updater) get(ctx context.Context, url string, limit time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// The request carries no token, no version, and nothing about the person.
	req.Header.Set("User-Agent", "vcs")
	hc := u.HTTP
	if hc == nil {
		// The same limit as the context of this call.
		hc = &http.Client{Timeout: limit}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered HTTP %d", req.URL.Host, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err == nil && len(b) > maxSize {
		err = errors.New("the file is too large")
	}
	return b, err
}

// Latest asks for the newest release.
func (u *Updater) Latest(ctx context.Context) (Release, error) {
	api := u.API
	if api == "" {
		api = DefaultAPI
	}
	var rel Release
	b, err := u.get(ctx, api, 30*time.Second)
	if err != nil {
		return rel, err
	}
	if err := json.Unmarshal(b, &rel); err != nil {
		return rel, err
	}
	if _, ok := parse(rel.Tag); !ok {
		return rel, fmt.Errorf("the newest release has the tag %q, which vcs cannot compare", rel.Tag)
	}
	return rel, nil
}

// target is the binary file, after each symbolic link.
func (u *Updater) target() string {
	if p, err := filepath.EvalSymlinks(u.Self); err == nil {
		return p
	}
	return u.Self
}

// Manager is the command of the package manager that installed this binary, or "".
func (u *Updater) Manager() string {
	p := filepath.ToSlash(u.target())
	for _, m := range []struct{ mark, command string }{
		{"/mise/installs/", "mise upgrade --bump github:matthewbaggett/vcs"},
		{"/.asdf/installs/", "asdf install vcs latest"},
		{"/Cellar/", "brew upgrade vcs"},
		{"/nix/store/", "the update command of Nix"},
		{"/scoop/apps/", "scoop update vcs"},
		{"/snap/", "snap refresh vcs"},
	} {
		if strings.Contains(p, m.mark) {
			return m.command
		}
	}
	if strings.HasPrefix(p, "/usr/bin/") || strings.HasPrefix(p, "/bin/") {
		return "the update command of your package manager"
	}
	return ""
}

// Writable reports whether this person can replace the binary.
func (u *Updater) Writable() bool {
	target := u.target()
	st, err := os.Stat(target)
	if err != nil || st.Mode().Perm()&0o200 == 0 {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".vcs-probe-*")
	if err != nil {
		return false
	}
	_ = f.Close()
	return os.Remove(f.Name()) == nil
}

// Command is what the person runs to update.
func (u *Updater) Command() string {
	if m := u.Manager(); m != "" {
		return m
	}
	if u.Writable() {
		return "vcs update"
	}
	return "vcs update, as a user who can write to " + u.target()
}

// Apply downloads the binary of a release, compares it with the release checksums, and puts it
// in the place of this one in one rename.
func (u *Updater) Apply(ctx context.Context, rel Release) error {
	goos, goarch := u.GOOS, u.GOARCH
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	name := fmt.Sprintf("vcs_%s_%s_%s", rel.Tag, goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	urls := map[string]string{}
	for _, a := range rel.Assets {
		urls[a.Name] = a.URL
	}
	sums := "vcs_" + rel.Tag + "_checksums.txt"
	if urls[name] == "" || urls[sums] == "" {
		return fmt.Errorf("the release %s has no %s with a checksum file", rel.Tag, name)
	}
	list, err := u.get(ctx, urls[sums], time.Minute)
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(list), "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = f[0]
		}
	}
	if want == "" {
		return fmt.Errorf("%s has no line for %s", sums, name)
	}
	data, err := u.get(ctx, urls[name], 5*time.Minute)
	if err != nil {
		return err
	}
	if got := sha256.Sum256(data); !strings.EqualFold(hex.EncodeToString(got[:]), want) {
		return fmt.Errorf("the checksum of %s does not match, so vcs keeps the old binary", name)
	}
	return replace(u.target(), data, goos)
}

func replace(target string, data []byte, goos string) error {
	st, err := os.Stat(target)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".vcs-new-*")
	if err != nil {
		return err
	}
	// After a good rename, there is nothing left to remove.
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(f.Name(), st.Mode().Perm())
	}
	if err != nil {
		return err
	}
	if goos != "windows" {
		return os.Rename(f.Name(), target)
	}
	// Windows cannot write over a program that runs, but it can rename it.
	old := target + ".old"
	_ = os.Remove(old)
	if err := os.Rename(target, old); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), target); err != nil {
		return errors.Join(err, os.Rename(old, target))
	}
	return nil
}
