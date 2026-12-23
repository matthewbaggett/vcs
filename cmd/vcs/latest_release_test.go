package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeReleases holds the one release and the one tag that the script replaces.
type fakeReleases struct {
	head   string
	id     int
	commit string // the commit of the release, or "" with no release
	tag    bool
	files  map[string]string
}

func (f *fakeReleases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/branches/main":
		_, _ = fmt.Fprintf(w, `{"commit":{"id":%q}}`, f.head)
	case r.Method == http.MethodGet && path == "/releases/tags/latest" && f.commit != "":
		_, _ = fmt.Fprintf(w, `{"id":%d}`, f.id)
	case r.Method == http.MethodDelete && path == fmt.Sprintf("/releases/%d", f.id) && f.commit != "":
		f.commit, f.files = "", nil
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete && (path == "/tags/latest" || path == "/git/refs/tags/latest") && f.tag:
		f.tag = false
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && path == "/releases" && f.commit == "" && !f.tag:
		var in struct {
			Tag    string `json:"tag_name"`
			Commit string `json:"target_commitish"`
			Pre    bool   `json:"prerelease"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Tag != "latest" || !in.Pre {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.id, f.commit, f.tag, f.files = f.id+1, in.Commit, true, map[string]string{}
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"id":%d}`, f.id)
	case r.Method == http.MethodPost && path == fmt.Sprintf("/releases/%d/assets", f.id):
		body := io.Reader(r.Body)
		if file, _, err := r.FormFile("attachment"); err == nil {
			body = file
		}
		b, _ := io.ReadAll(body)
		f.files[r.URL.Query().Get("name")] = string(b)
		w.WriteHeader(http.StatusCreated)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestLatestRelease(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "jq", "sha256sum"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not here")
		}
	}
	for _, forge := range []string{"forgejo", "github"} {
		fake := &fakeReleases{}
		srv := httptest.NewServer(fake)
		defer srv.Close()
		publish := func(sha, version, content string) {
			t.Helper()
			dist := t.TempDir()
			for _, name := range []string{"linux_amd64", "windows_arm64.exe", "checksums.txt"} {
				if err := os.WriteFile(filepath.Join(dist, "vcs_"+version+"_"+name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), "bash", "../../.forgejo/scripts/latest-release.sh", forge, dist)
			cmd.Env = append(os.Environ(), "VERSION="+version, "GITHUB_SHA="+sha, "API="+srv.URL, "UPLOAD="+srv.URL,
				"TOKEN=x", "HEAD_API="+srv.URL, "HEAD_TOKEN=x", "WAIT=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v: %s", forge, err, out)
			}
		}
		fake.head = "aaa"
		publish("aaa", "dev-aaa", "first")
		fake.head = "bbb"
		publish("bbb", "dev-bbb", "second")
		// A late run of the first push changes nothing.
		publish("aaa", "dev-aaa", "first")

		var names []string
		for n := range fake.files {
			names = append(names, n)
		}
		slices.Sort(names)
		if got := strings.Join(names, " "); got != "vcs_checksums.txt vcs_linux_amd64 vcs_windows_arm64.exe" {
			t.Errorf("%s files: %s", forge, got)
		}
		if fake.commit != "bbb" || fake.files["vcs_linux_amd64"] != "second" {
			t.Errorf("%s: the release is of %q with %q", forge, fake.commit, fake.files["vcs_linux_amd64"])
		}
		if sums := fake.files["vcs_checksums.txt"]; !strings.Contains(sums, "  vcs_linux_amd64\n") || strings.Contains(sums, "checksums") {
			t.Errorf("%s checksums: %q", forge, sums)
		}
	}
}
