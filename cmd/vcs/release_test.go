package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeRelease struct {
	ID     int         `json:"id"`
	Tag    string      `json:"tag_name"`
	Commit string      `json:"target_commitish"`
	Pre    bool        `json:"prerelease"`
	Draft  bool        `json:"draft"`
	Assets []fakeAsset `json:"assets"`
}

type fakeAsset struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	content string
}

// fakeForge holds releases as Forgejo and GitHub do, as far as the script reads them.
type fakeForge struct {
	head     string
	next     int
	releases []*fakeRelease
	tags     map[string]bool
	// breaks makes this many uploads fail, and each leaves a broken file behind.
	breaks int
}

func (f *fakeForge) find(id string) *fakeRelease {
	for _, r := range f.releases {
		if strconv.Itoa(r.ID) == id {
			return r
		}
	}
	return nil
}

func (f *fakeForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.URL.Path == "/branches/main":
		_, _ = fmt.Fprintf(w, `{"commit":{"id":%q}}`, f.head)
	case r.Method == http.MethodGet && r.URL.Path == "/releases":
		_ = json.NewEncoder(w).Encode(f.releases)
	case r.Method == http.MethodPost && r.URL.Path == "/releases":
		in := &fakeRelease{}
		if json.NewDecoder(r.Body).Decode(in) != nil || slices.ContainsFunc(f.releases, func(o *fakeRelease) bool { return o.Tag == in.Tag }) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		f.next++
		in.ID = f.next
		f.releases = append(f.releases, in)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(in)
	case r.Method == http.MethodDelete && (strings.HasPrefix(r.URL.Path, "/tags/") || strings.HasPrefix(r.URL.Path, "/git/refs/tags/")):
		delete(f.tags, parts[len(parts)-1])
		w.WriteHeader(http.StatusNoContent)
	case len(parts) == 2:
		f.release(w, r, parts[1])
	case parts[len(parts)-1] == "assets" && r.Method == http.MethodPost:
		f.upload(w, r, parts[1])
	case r.Method == http.MethodDelete:
		// Forgejo names the release of an asset, and GitHub does not.
		for _, rel := range f.releases {
			rel.Assets = slices.DeleteFunc(rel.Assets, func(a fakeAsset) bool { return strconv.Itoa(a.ID) == parts[len(parts)-1] })
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeForge) release(w http.ResponseWriter, r *http.Request, id string) {
	rel := f.find(id)
	if rel == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodDelete:
		f.releases = slices.DeleteFunc(f.releases, func(o *fakeRelease) bool { return o == rel })
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodPatch:
		_ = json.NewDecoder(r.Body).Decode(rel)
		f.tags[rel.Tag] = true
	}
	_ = json.NewEncoder(w).Encode(rel)
}

func (f *fakeForge) upload(w http.ResponseWriter, r *http.Request, id string) {
	rel, name := f.find(id), r.URL.Query().Get("name")
	if rel == nil || slices.ContainsFunc(rel.Assets, func(a fakeAsset) bool { return a.Name == name }) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	body := io.Reader(r.Body)
	if file, _, err := r.FormFile("attachment"); err == nil {
		body = file
	}
	b, _ := io.ReadAll(body)
	f.next++
	if f.breaks > 0 {
		f.breaks--
		rel.Assets = append(rel.Assets, fakeAsset{f.next, name, "broken"})
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	rel.Assets = append(rel.Assets, fakeAsset{f.next, name, string(b)})
	w.WriteHeader(http.StatusCreated)
}

func (r *fakeRelease) files() map[string]string {
	m := map[string]string{}
	for _, a := range r.Assets {
		m[a.Name] = a.content
	}
	return m
}

// publish runs the script, and says whether it passed.
func publish(t *testing.T, url, forge, tag, sha, content string) bool {
	t.Helper()
	version := tag
	var extra []string
	if tag == "dev" {
		version = "dev-" + sha
		extra = []string{"ROLLING=1", "PRERELEASE=true"}
	} else {
		extra = []string{"PRERELEASE=false"}
	}
	dist := t.TempDir()
	for _, name := range []string{"linux_amd64", "windows_arm64.exe", "checksums.txt"} {
		if err := os.WriteFile(filepath.Join(dist, "vcs_"+version+"_"+name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "bash", "../../.forgejo/scripts/release.sh", forge, dist)
	cmd.Env = append(os.Environ(), "TAG="+tag, "VERSION="+version, "GITHUB_SHA="+sha, "API="+url, "UPLOAD="+url,
		"TOKEN=x", "HEAD_API="+url, "HEAD_TOKEN=x", "WAIT=0")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("%s: %v: %s", forge, err, out)
	}
	return err == nil
}

func releaseTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"bash", "curl", "jq", "sha256sum"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not here")
		}
	}
}

func TestDevRelease(t *testing.T) {
	releaseTools(t)
	for _, forge := range []string{"forgejo", "github"} {
		fake := &fakeForge{tags: map[string]bool{}}
		srv := httptest.NewServer(fake)
		defer srv.Close()
		fake.head = "aaa"
		ok := publish(t, srv.URL, forge, "dev", "aaa", "first")
		fake.head = "bbb"
		ok = publish(t, srv.URL, forge, "dev", "bbb", "second") && ok
		// A late run of the first push changes nothing.
		ok = publish(t, srv.URL, forge, "dev", "aaa", "first") && ok
		if !ok || len(fake.releases) != 1 {
			t.Fatalf("%s: passed %v with %d releases", forge, ok, len(fake.releases))
		}
		rel, files := fake.releases[0], fake.releases[0].files()
		if got := strings.Join(slices.Sorted(maps.Keys(files)), " "); got != "vcs_checksums.txt vcs_linux_amd64 vcs_windows_arm64.exe" {
			t.Errorf("%s files: %s", forge, got)
		}
		if rel.Commit != "bbb" || !rel.Pre || rel.Draft || files["vcs_linux_amd64"] != "second" {
			t.Errorf("%s: %+v", forge, rel)
		}
		if sums := files["vcs_checksums.txt"]; !strings.Contains(sums, "  vcs_linux_amd64\n") || strings.Contains(sums, "checksums") {
			t.Errorf("%s checksums: %q", forge, sums)
		}
	}
}

func TestReleaseSurvivesAFault(t *testing.T) {
	releaseTools(t)
	for _, forge := range []string{"forgejo", "github"} {
		fake := &fakeForge{tags: map[string]bool{}, breaks: 2}
		srv := httptest.NewServer(fake)
		defer srv.Close()
		// Two broken uploads, then success, in one run.
		if !publish(t, srv.URL, forge, "v1.0.0", "aaa", "one") {
			t.Fatalf("%s: the run did not pass", forge)
		}
		// A run that dies leaves a draft, which never counts as latest.
		fake.breaks = 100
		if publish(t, srv.URL, forge, "v1.0.1", "bbb", "two") {
			t.Fatalf("%s: the broken run passed", forge)
		}
		if rel := fake.releases[1]; !rel.Draft {
			t.Errorf("%s: a half made release is public: %+v", forge, rel)
		}
		// The same job again repairs it, and makes no second release.
		fake.breaks = 0
		if !publish(t, srv.URL, forge, "v1.0.1", "bbb", "two") || len(fake.releases) != 2 {
			t.Fatalf("%s: the second run left %d releases", forge, len(fake.releases))
		}
		rel := fake.releases[1]
		if files := rel.files(); rel.Draft || len(files) != 3 || files["vcs_v1.0.1_linux_amd64"] != "two" {
			t.Errorf("%s: %+v", forge, rel)
		}
	}
}

// reset drops the connection with a TCP reset, as GitHub did to the list read.
func reset(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	conn, _, err := w.(http.Hijacker).Hijack()
	if err != nil {
		t.Error(err)
		return
	}
	if err := conn.(*net.TCPConn).SetLinger(0); err != nil {
		t.Error(err)
	}
	_ = conn.Close()
}

func TestReleaseTriesARepeatableCallAgain(t *testing.T) {
	releaseTools(t)
	for _, forge := range []string{"forgejo", "github"} {
		t.Run(forge, func(t *testing.T) {
			t.Parallel()
			fake := &fakeForge{tags: map[string]bool{}, head: "aaa"}
			var faults atomic.Bool
			var seen sync.Map
			// The first try of each call that is not a POST gets a reset.
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, again := seen.LoadOrStore(r.Method+" "+r.URL.Path, true); faults.Load() && !again && r.Method != http.MethodPost {
					reset(t, w)
					return
				}
				fake.ServeHTTP(w, r)
			}))
			defer srv.Close()
			if !publish(t, srv.URL, forge, "dev", "aaa", "first") {
				t.Fatal("the first run did not pass")
			}
			// The second run replaces a release, so it makes each kind of call.
			seen.Clear()
			faults.Store(true)
			fake.head = "bbb"
			if !publish(t, srv.URL, forge, "dev", "bbb", "second") || len(fake.releases) != 1 {
				t.Fatalf("the run with resets left %d releases", len(fake.releases))
			}
			if rel := fake.releases[0]; rel.Draft || rel.files()["vcs_linux_amd64"] != "second" {
				t.Errorf("%+v", rel)
			}
		})
	}
}

func TestReleaseSendsACreateOnce(t *testing.T) {
	releaseTools(t)
	// The forge makes the release, and then loses the answer.
	lost := map[string]func(*testing.T, http.ResponseWriter){
		"reset": reset,
		"502":   func(_ *testing.T, w http.ResponseWriter) { w.WriteHeader(http.StatusBadGateway) },
	}
	for _, forge := range []string{"forgejo", "github"} {
		for name, lose := range lost {
			t.Run(forge+" "+name, func(t *testing.T) {
				t.Parallel()
				fake := &fakeForge{tags: map[string]bool{}}
				var creates atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodPost && r.URL.Path == "/releases" && creates.Add(1) == 1 {
						fake.ServeHTTP(httptest.NewRecorder(), r)
						lose(t, w)
						return
					}
					fake.ServeHTTP(w, r)
				}))
				defer srv.Close()
				if !publish(t, srv.URL, forge, "v1.0.0", "aaa", "one") {
					t.Fatal("the run did not pass")
				}
				if creates.Load() != 1 || len(fake.releases) != 1 || fake.releases[0].Draft {
					t.Errorf("%d creates, %d releases", creates.Load(), len(fake.releases))
				}
			})
		}
	}
}
