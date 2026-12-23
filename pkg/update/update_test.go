package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// releases serves one release with a Linux binary. sum is the line of the checksum file, and ""
// takes the true sum.
func releases(t *testing.T, tag, sum string) *httptest.Server {
	t.Helper()
	const binary = "new"
	name := "vcs_" + tag + "_linux_amd64"
	if sum == "" {
		sum = fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(binary)), name)
	}
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" || r.Header.Get("User-Agent") != "vcs" {
			t.Errorf("headers: %q %q", a, r.Header.Get("User-Agent"))
		}
		switch r.URL.Path {
		case "/latest":
			_, _ = fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":"%s/bin"},{"name":"vcs_%s_checksums.txt","browser_download_url":"%s/sums"}]}`, tag, name, s.URL, tag, s.URL)
		case "/bin":
			_, _ = w.Write([]byte(binary))
		case "/sums":
			_, _ = w.Write([]byte(sum))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func rig(t *testing.T, s *httptest.Server) *Updater {
	t.Helper()
	dir := t.TempDir()
	self := filepath.Join(dir, "vcs")
	if err := os.WriteFile(self, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	u := &Updater{Version: "v0.0.1", Self: self, CacheDir: filepath.Join(dir, "cache"), ConfigDir: filepath.Join(dir, "config"), GOOS: "linux", GOARCH: "amd64"}
	if s != nil {
		u.API = s.URL + "/latest"
	}
	return u
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.0.16", "v0.0.15", true}, {"v0.1.0", "v0.0.99", true}, {"v0.0.15", "v0.0.15", false},
		{"v0.0.14", "v0.0.15", false}, {"v0.0.16", "dev-1234567", false}, {"nightly", "v0.0.1", false},
		{"v0.0.-1", "v0.0.1", false},
	} {
		if Newer(c.latest, c.current) != c.want {
			t.Errorf("Newer(%s, %s)", c.latest, c.current)
		}
	}
}

func TestEnabled(t *testing.T) {
	u := rig(t, nil)
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if !u.Enabled(get, true) || u.Enabled(get, false) {
		t.Fatal("a release at a terminal checks, and a pipe does not")
	}
	for _, k := range []string{OffVariable, "CI", "GIT_DIR"} {
		env[k] = "1"
		if u.Enabled(get, true) {
			t.Error(k)
		}
		delete(env, k)
	}
	if err := u.SaveSettings(Settings{NoCheck: true}); err != nil || u.Enabled(get, true) {
		t.Error("the setting turns the check off", err)
	}
	u = rig(t, nil)
	u.Version = "dev-1234567"
	if u.Enabled(get, true) {
		t.Error("a development build checks")
	}
}

// The check runs once a day, and so does the notice.
func TestDaily(t *testing.T) {
	u := rig(t, releases(t, "v0.0.2", ""))
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	u.Now = func() time.Time { return now }
	if notice, check := u.Daily(); notice != "" || !check {
		t.Fatal("the first run:", notice, check)
	}
	u.Background(context.Background())
	if content(t, u.Self) != "old" {
		t.Error("the automatic update is off, and it changed the binary")
	}
	notice, check := u.Daily()
	if notice != "vcs v0.0.2 is out. You have v0.0.1. To update, run: vcs update" || check {
		t.Error("after the check:", notice, check)
	}
	if notice, _ := u.Daily(); notice != "" {
		t.Error("a second notice on the same day:", notice)
	}
	now = now.Add(25 * time.Hour)
	if notice, check := u.Daily(); notice == "" || !check {
		t.Error("the next day:", notice, check)
	}
}

func TestAutomaticUpdate(t *testing.T) {
	u := rig(t, releases(t, "v0.0.2", ""))
	if err := u.SaveSettings(Settings{Auto: true}); err != nil {
		t.Fatal(err)
	}
	u.Background(context.Background())
	if content(t, u.Self) != "new" {
		t.Fatal("the binary is old")
	}
	if st, err := os.Stat(u.Self); err != nil || st.Mode().Perm() != 0o755 {
		t.Error("mode:", st.Mode(), err)
	}
	u.Version = "v0.0.2"
	if notice, _ := u.Daily(); notice != "vcs updated itself from v0.0.1 to v0.0.2." {
		t.Error("notice:", notice)
	}
	if notice, _ := u.Daily(); notice != "" {
		t.Error("the notice stays:", notice)
	}
}

func TestBadChecksumKeepsTheBinary(t *testing.T) {
	for _, sum := range []string{"00  vcs_v0.0.2_linux_amd64\n", "00  another_file\n"} {
		u := rig(t, releases(t, "v0.0.2", sum))
		rel, err := u.Latest(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := u.Apply(context.Background(), rel); err == nil || content(t, u.Self) != "old" {
			t.Error(sum, err)
		}
		if left, _ := filepath.Glob(filepath.Join(filepath.Dir(u.Self), ".vcs-*")); len(left) != 0 {
			t.Error("left:", left)
		}
	}
}

func TestNetworkFaultIsSilent(t *testing.T) {
	s := releases(t, "v0.0.2", "")
	u := rig(t, s)
	s.Close()
	u.Background(context.Background())
	if _, err := os.Stat(u.statePath()); !os.IsNotExist(err) {
		t.Error("a failed check wrote an answer", err)
	}
	u = rig(t, releases(t, "nightly", ""))
	if _, err := u.Latest(context.Background()); err == nil {
		t.Error("a tag with no number passed")
	}
	u.API += "-missing"
	if _, err := u.Latest(context.Background()); err == nil {
		t.Error("HTTP 404 passed")
	}
}

func TestManagerAndWritable(t *testing.T) {
	u := rig(t, nil)
	if u.Manager() != "" || !u.Writable() || u.Command() != "vcs update" {
		t.Error("a plain file:", u.Manager(), u.Writable(), u.Command())
	}
	if err := os.Chmod(u.Self, 0o500); err != nil {
		t.Fatal(err)
	}
	if u.Writable() || !strings.Contains(u.Command(), "as a user who can write") {
		t.Error("a read-only file:", u.Command())
	}
	u.Self = "/home/x/.local/share/mise/installs/github-matthewbaggett-vcs/0.0.14/vcs"
	if !strings.HasPrefix(u.Command(), "mise upgrade") {
		t.Error("mise:", u.Command())
	}
	u.Self = "/usr/bin/vcs"
	if !strings.Contains(u.Command(), "package manager") {
		t.Error("system:", u.Command())
	}
}

// Windows cannot write over a program that runs, so the old one moves aside.
func TestReplaceOnWindows(t *testing.T) {
	u := rig(t, nil)
	if err := replace(u.Self, []byte("new"), "windows"); err != nil {
		t.Fatal(err)
	}
	if content(t, u.Self) != "new" || content(t, u.Self+".old") != "old" {
		t.Error("the files")
	}
}
