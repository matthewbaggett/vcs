package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/cli"
	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
	"git.grey.ooo/packages/vcs/pkg/forge/github"
	"git.grey.ooo/packages/vcs/pkg/lint"
)

// The script tests run vcs from this test binary: the real verbs and the real drivers, with the
// address of a fake forge. The binary itself only knows https.
func TestMain(m *testing.M) {
	kind, url, ok := strings.Cut(os.Getenv("VCS_SCRIPT_TEST"), " ")
	if !ok {
		os.Exit(m.Run())
	}
	checkers, cfg, err := lint.Setup(".", "")
	if err != nil {
		panic(err)
	}
	os.Exit(cli.Run(context.Background(), os.Args[1:], cli.Env{
		Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv,
		Checkers: checkers, Advisory: cfg.IsAdvisory,
		NewClient: func(_, repo string) (forge.Client, error) {
			if kind == "github" {
				return github.New(github.Config{BaseURL: url, Repo: repo, Token: os.Getenv("GITHUB_TOKEN")}), nil
			}
			return forgejo.New(forgejo.Config{BaseURL: url, Repo: repo, Token: os.Getenv("VCS_TOKEN")}), nil
		},
	}))
}

type fakeRelease struct {
	ID     int         `json:"id"`
	Tag    string      `json:"tag_name"`
	Commit string      `json:"target_commitish"`
	Pre    bool        `json:"prerelease"`
	Draft  bool        `json:"draft"`
	Body   string      `json:"body"`
	Assets []fakeAsset `json:"assets"`
	Upload string      `json:"upload_url,omitempty"`
}

type fakeAsset struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	content string
}

// fakeForge holds releases as Forgejo and GitHub do, as far as vcs reads them.
type fakeForge struct {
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
	path, ok := strings.CutPrefix(strings.TrimPrefix(r.URL.Path, "/api/v1"), "/repos/o/r/")
	if !ok || r.Header.Get("Authorization") == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	parts := strings.Split(path, "/")
	switch {
	case r.Method == http.MethodGet && path == "releases":
		list := f.releases
		if p := r.URL.Query().Get("page"); p != "" && p != "1" {
			list = nil
		}
		_ = json.NewEncoder(w).Encode(append([]*fakeRelease{}, list...))
	case r.Method == http.MethodPost && path == "releases":
		in := &fakeRelease{}
		if json.NewDecoder(r.Body).Decode(in) != nil || slices.ContainsFunc(f.releases, func(o *fakeRelease) bool { return o.Tag == in.Tag }) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		f.next++
		in.ID = f.next
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			up := url.URL{Scheme: "http", Host: r.Host, Path: r.URL.Path + "/" + strconv.Itoa(in.ID) + "/assets"}
			in.Upload = up.String() + "{?name,label}"
		}
		f.releases = append(f.releases, in)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(in)
	case r.Method == http.MethodDelete && (strings.HasPrefix(path, "tags/") || strings.HasPrefix(path, "git/refs/tags/")):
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
	a := fakeAsset{f.next, name, string(b)}
	rel.Assets = append(rel.Assets, a)
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(a)
}

func (r *fakeRelease) files() map[string]string {
	m := map[string]string{}
	for _, a := range r.Assets {
		m[a.Name] = a.content
	}
	return m
}

// gitShim stands for git. It answers the read of the head of main from the file beside it, and
// it fails once when the file `fail` is there.
const gitShim = `#!/usr/bin/env bash
here=$(dirname "$0")
[ "$*" = "ls-remote origin refs/heads/main" ] || exit 64
if [ -e "$here/fail" ]; then rm "$here/fail"; exit 128; fi
printf '%s\trefs/heads/main\n' "$(cat "$here/head")"
`

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

// run is one run of the script.
type run struct {
	url, forge, tag, sha, content string
	head                          string   // the head of main
	bin                           string   // the directory of the git shim, or "" for a new one
	env                           []string // more variables, which win
}

// script runs the script, and says whether it passed.
func script(t *testing.T, in run) bool {
	t.Helper()
	version := in.tag
	extra := []string{"PRERELEASE=false"}
	if in.tag == "dev" {
		version = "dev-" + in.sha
		extra = []string{"ROLLING=1", "PRERELEASE=true"}
	}
	dist := t.TempDir()
	for _, name := range []string{"linux_amd64", "windows_arm64.exe", "checksums.txt"} {
		write(t, filepath.Join(dist, "vcs_"+version+"_"+name), in.content)
	}
	bin := in.bin
	if bin == "" {
		bin = t.TempDir()
	}
	write(t, filepath.Join(bin, "git"), gitShim)
	write(t, filepath.Join(bin, "head"), in.head)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(bin, "vcs")
	write(t, shim, "#!/usr/bin/env bash\nVCS_SCRIPT_TEST='"+in.forge+" "+in.url+"' exec '"+self+"' \"$@\"\n")
	notes := filepath.Join(bin, "notes.md")
	write(t, notes, "## What changes\n\n- A new thing.\n")
	cmd := exec.CommandContext(t.Context(), "bash", "../../.forgejo/scripts/release.sh", in.forge, dist)
	cmd.Env = append(os.Environ(), "TAG="+in.tag, "VERSION="+version, "GITHUB_SHA="+in.sha, "HOST=https://forge.example",
		"REPO=o/r", "TOKEN=x", "VCS="+shim, "NOTES="+notes, "WAIT=0", "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Env = append(cmd.Env, extra...)
	cmd.Env = append(cmd.Env, in.env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("%s: %v: %s", in.forge, err, out)
	}
	return err == nil
}

// publish runs the script, and says whether it passed.
func publish(t *testing.T, url, forge, tag, sha, content, head string) bool {
	t.Helper()
	return script(t, run{url: url, forge: forge, tag: tag, sha: sha, content: content, head: head})
}

func releaseTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"bash", "sha256sum"} {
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
		ok := publish(t, srv.URL, forge, "dev", "aaa", "first", "aaa")
		ok = publish(t, srv.URL, forge, "dev", "bbb", "second", "bbb") && ok
		// A late run of the first push changes nothing.
		ok = publish(t, srv.URL, forge, "dev", "aaa", "first", "bbb") && ok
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
		if !publish(t, srv.URL, forge, "v1.0.0", "aaa", "one", "") {
			t.Fatalf("%s: the run did not pass", forge)
		}
		// A run that dies leaves a draft, which never counts as latest.
		fake.breaks = 100
		if publish(t, srv.URL, forge, "v1.0.1", "bbb", "two", "") {
			t.Fatalf("%s: the broken run passed", forge)
		}
		if rel := fake.releases[1]; !rel.Draft {
			t.Errorf("%s: a half made release is public: %+v", forge, rel)
		}
		// The same job again repairs it, and makes no second release.
		fake.breaks = 0
		if !publish(t, srv.URL, forge, "v1.0.1", "bbb", "two", "") || len(fake.releases) != 2 {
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
			fake := &fakeForge{tags: map[string]bool{}}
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
			if !publish(t, srv.URL, forge, "dev", "aaa", "first", "aaa") {
				t.Fatal("the first run did not pass")
			}
			// The second run replaces a release, so it makes each kind of call.
			seen.Clear()
			faults.Store(true)
			// The read of the head of main fails once too.
			bin := t.TempDir()
			write(t, filepath.Join(bin, "fail"), "")
			if !script(t, run{url: srv.URL, forge: forge, tag: "dev", sha: "bbb", content: "second", head: "bbb", bin: bin}) || len(fake.releases) != 1 {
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
					if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/releases") && creates.Add(1) == 1 {
						fake.ServeHTTP(httptest.NewRecorder(), r)
						lose(t, w)
						return
					}
					fake.ServeHTTP(w, r)
				}))
				defer srv.Close()
				if !publish(t, srv.URL, forge, "v1.0.0", "aaa", "one", "") {
					t.Fatal("the run did not pass")
				}
				if creates.Load() != 1 || len(fake.releases) != 1 || fake.releases[0].Draft {
					t.Errorf("%d creates, %d releases", creates.Load(), len(fake.releases))
				}
			})
		}
	}
}

func TestReleaseStopsWithNoHeadOfMain(t *testing.T) {
	releaseTools(t)
	fake := &fakeForge{tags: map[string]bool{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	if publish(t, srv.URL, "forgejo", "dev", "aaa", "first", "") || len(fake.releases) != 0 {
		t.Errorf("a run that could not read main made %d releases", len(fake.releases))
	}
}

// With no VCS, the script runs the build in dist. This is the whole binary, with its own token,
// its own detection of the forge, and https, as a publish job runs it.
func TestReleaseWithTheBuiltBinary(t *testing.T) {
	releaseTools(t)
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		t.Skip("the publish jobs run on Linux")
	}
	bin := filepath.Join(t.TempDir(), "vcs")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	built, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeForge{tags: map[string]bool{}}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/version" {
			_, _ = io.WriteString(w, `{"version":"13.0.0+forgejo"}`)
			return
		}
		fake.ServeHTTP(w, r)
	}))
	defer srv.Close()
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	write(t, cert, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})))
	dist := filepath.Join(dir, "dist")
	if err := os.Mkdir(dist, 0o700); err != nil {
		t.Fatal(err)
	}
	name := "vcs_v1.0.0_linux_" + runtime.GOARCH
	// The artifact of a publish job has no execute bit.
	if err := os.WriteFile(filepath.Join(dist, name), built, 0o600); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(dir, "notes.md")
	write(t, notes, "## What changes\n\n- A new thing.\n")
	cmd := exec.CommandContext(t.Context(), "bash", "../../.forgejo/scripts/release.sh", "forgejo", dist)
	cmd.Env = append(os.Environ(), "NOTES="+notes, "TAG=v1.0.0", "VERSION=v1.0.0", "PRERELEASE=false", "GITHUB_SHA=aaa", "HOST="+srv.URL,
		"REPO=o/r", "TOKEN=x", "WAIT=0", "VCS=", "HOME="+dir, "XDG_CONFIG_HOME="+dir, "XDG_CACHE_HOME="+dir,
		"VCS_CONFIG_DIR="+dir, "VCS_TOKEN=", "SSL_CERT_FILE="+cert, "DBUS_SESSION_BUS_ADDRESS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if len(fake.releases) != 1 || fake.releases[0].Draft || fake.releases[0].files()[name] != string(built) {
		t.Errorf("%d releases", len(fake.releases))
	}
	// The page holds the release text, with no trace line.
	if body := fake.releases[0].Body; body != "## What changes\n\n- A new thing.\n" {
		t.Errorf("text: %q", body)
	}
}
