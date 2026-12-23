package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
)

// tracker is a small fake Forgejo. It keeps each write and each token header it gets.
type tracker struct {
	issues, labels string
	writes, auth   []string
	broken         bool
}

func (f *tracker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/repos/o/r/")
	body, _ := io.ReadAll(r.Body)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	if r.Method != http.MethodGet {
		f.writes = append(f.writes, r.Method+" "+path+" "+string(body))
	}
	reply := func(s string) { _, _ = io.WriteString(w, s) }
	switch {
	case f.broken:
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	case strings.HasPrefix(path, "actions/runs/"):
		reply(`{"html_url":"https://forge.test/o/r/actions/runs/7"}`)
	case r.Method == http.MethodGet && path == "issues":
		reply(f.issues)
	case r.Method == http.MethodGet && path == "labels":
		reply(f.labels)
	case path == "labels":
		f.labels = `[{"id":9,"name":"ci-failure"}]`
		w.WriteHeader(http.StatusCreated)
		reply(`{"id":9}`)
	case path == "issues":
		w.WriteHeader(http.StatusCreated)
		reply(`{"number":42}`)
	case strings.HasSuffix(path, "/comments"):
		w.WriteHeader(http.StatusCreated)
		reply(`{"id":1,"html_url":"x"}`)
	default:
		w.WriteHeader(http.StatusCreated)
		reply(`{}`)
	}
}

const openIssue = `[{"number":8,"state":"open","title":"Workflow failing: Security sweep","labels":[{"name":"ci-failure"}]},
{"number":5,"state":"open","title":"Workflow failing: Security sweep","labels":[{"name":"ci-failure"}]}]`

func TestCINotify(t *testing.T) {
	summary := filepath.Join(t.TempDir(), "summary.txt")
	if err := os.WriteFile(summary, []byte("boom: CVE-2026-0001\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	long := filepath.Join(t.TempDir(), "long.txt")
	if err := os.WriteFile(long, bytes.Repeat([]byte("é"), maxSummary), 0o600); err != nil {
		t.Fatal(err)
	}
	other := `[{"number":6,"state":"open","title":"Workflow failing: Other","labels":[{"name":"ci-failure"}]}]`
	cases := []struct {
		name         string
		fake         tracker
		args         []string
		env          map[string]string
		code         int
		out          string
		writes, lack []string
	}{
		{name: "first failure", fake: tracker{issues: `[]`, labels: `[]`}, args: []string{"--result", "failure", "--summary-file", summary},
			out: "opened #42", writes: []string{"POST labels", "#d73a4a", "POST issues", `"labels":[9]`, "Workflow failing: Security sweep", "CVE-2026-0001", "actions/runs/7", "0123456789`](", "closes by itself"}},
		{name: "the label exists", fake: tracker{issues: `[]`, labels: `[{"id":3,"name":"ci-failure"}]`}, args: []string{"--result=failure"},
			out: "opened #42", writes: []string{`"labels":[3]`}, lack: []string{"POST labels", "Summary"}},
		{name: "a second failure", fake: tracker{issues: openIssue}, args: []string{"--result", "failure"},
			out: "added a comment to #5", writes: []string{"POST issues/5/comments", "failed again"}, lack: []string{"POST issues {"}},
		{name: "the issue of another workflow", fake: tracker{issues: other, labels: `[{"id":3,"name":"ci-failure"}]`}, args: []string{"--result", "failure"},
			out: "opened #42"},
		{name: "a long summary", fake: tracker{issues: openIssue}, args: []string{"--result", "failure", "--summary-file", long},
			out: "added a comment", writes: []string{"[cut: the run log holds the rest]"}},
		{name: "success closes", fake: tracker{issues: openIssue}, args: []string{"--result", "success", "--summary-file", summary},
			out: "closed #5", writes: []string{"POST issues/5/comments", "passed", "PATCH issues/5", `"state":"closed"`}, lack: []string{"CVE"}},
		{name: "success with no issue", fake: tracker{issues: `[]`}, args: []string{"--result", "success"}, out: `no open issue for "Security sweep"`},
		{name: "cancelled", args: []string{"--result", "cancelled"}, out: "Nothing to report"},
		{name: "skipped", args: []string{"--result", "skipped"}, out: "Nothing to report"},
		{name: "a call fails", fake: tracker{broken: true}, args: []string{"--result", "failure"}, code: ExitFail, out: "500"},
		{name: "a bad result", args: []string{"--result", "maybe"}, code: ExitUsage, out: "usage: vcs ci notify"},
		{name: "no key", args: []string{"--result", "failure"}, env: map[string]string{"GITHUB_WORKFLOW": ""}, code: ExitUsage, out: "usage:"},
		{name: "no token", args: []string{"--result", "failure"}, env: map[string]string{"NOTIFY_TOKEN": ""}, code: ExitUsage, out: "set NOTIFY_TOKEN"},
		{name: "github", args: []string{"--result", "failure"}, env: map[string]string{"GITHUB_SERVER_URL": "https://github.com"}, code: ExitUnavailable, out: "Forgejo and Gitea only"},
		{name: "the token of the runner", fake: tracker{issues: `[]`}, args: []string{"--result", "success"},
			env: map[string]string{"NOTIFY_TOKEN": "", "GITHUB_TOKEN": "s3cret-token"}, out: "no open issue"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := c.fake
			srv := httptest.NewServer(&fake)
			defer srv.Close()
			vars := map[string]string{"GITHUB_SERVER_URL": srv.URL, "GITHUB_REPOSITORY": "o/r", "GITHUB_RUN_ID": "1234",
				"GITHUB_SHA": "0123456789abcdef", "GITHUB_WORKFLOW": "Security sweep", "NOTIFY_TOKEN": "s3cret-token"}
			for k, v := range c.env {
				vars[k] = v
			}
			var out, errb bytes.Buffer
			env := Env{Stdout: &out, Stderr: &errb, Getenv: func(k string) string { return vars[k] },
				NotifyClient: func(server, repo, token string) forge.Client {
					return forgejo.New(forgejo.Config{BaseURL: server, Repo: repo, Token: token})
				}}
			code := Run(context.Background(), append([]string{"ci", "notify"}, c.args...), env)
			said := out.String() + errb.String()
			if code != c.code || !strings.Contains(said, c.out) {
				t.Fatalf("%d %q", code, said)
			}
			wrote := strings.Join(fake.writes, "\n")
			for _, w := range c.writes {
				if !strings.Contains(wrote, w) {
					t.Errorf("no %q in %q", w, wrote)
				}
			}
			for _, l := range c.lack {
				if strings.Contains(wrote, l) {
					t.Errorf("%q is in %q", l, wrote)
				}
			}
			for _, a := range fake.auth {
				if !strings.Contains(a, "s3cret-token") {
					t.Errorf("a call with no token: %q", a)
				}
			}
			if strings.Contains(said+wrote, "s3cret") {
				t.Errorf("the token is in the output or a body: %q %q", said, wrote)
			}
			if c.fake.issues == "" && !c.fake.broken && len(fake.auth) != 0 {
				t.Errorf("a case with nothing to do made a call")
			}
		})
	}
}
