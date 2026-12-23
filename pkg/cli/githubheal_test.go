package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge/github"
)

// The tests here run the verbs on the GitHub driver, with a fake server.
func githubHealHost(t *testing.T, writes *[]string) *github.Client {
	t.Helper()
	const marked = `"labels":[{"name":"➕healing"}],"head":{"ref":"a"},"base":{"ref":"main"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			body, _ := io.ReadAll(req.Body)
			*writes = append(*writes, strings.TrimSpace(req.Method+" "+req.URL.Path+" "+string(body)))
			_, _ = w.Write([]byte(`{}`))
			return
		}
		switch req.URL.Path {
		case "/repos/o/r/labels":
			_, _ = w.Write([]byte(`[{"id":1,"name":"➕healing"}]`))
		case "/repos/o/r/pulls":
			rows := `{"number":4,"state":"open",` + marked + `}`
			if req.URL.Query().Get("state") == "all" {
				rows += `,{"number":3,"state":"closed",` + marked + `}`
			}
			_, _ = w.Write([]byte("[" + rows + "]"))
		case "/repos/o/r/pulls/4":
			_, _ = w.Write([]byte(`{"state":"open","mergeable":true,"head":{"sha":"abc"}}`))
		case "/repos/o/r/issues/3", "/repos/o/r/issues/4":
			_, _ = w.Write([]byte(`{"number":4,"labels":[{"name":"➕healing"}]}`))
		case "/repos/o/r/commits/abc/statuses":
			_, _ = w.Write([]byte(`[{"id":1,"context":"lint","state":"success","target_url":"https://ci/1","description":"ok"}]`))
		case "/repos/o/r/commits/abc/status":
			_, _ = w.Write([]byte(`{"statuses":[{"state":"success"}]}`))
		case "/repos/o/r/commits/abc/check-runs":
			_, _ = w.Write([]byte(`{"check_runs":[{"id":2,"name":"build","status":"completed","conclusion":"success","html_url":"https://ci/2","output":{"title":"built"}}]}`))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return github.New(github.Config{BaseURL: srv.URL, Repo: "o/r", HTTP: srv.Client()})
}

func TestPRStatusesOnGitHub(t *testing.T) {
	var writes []string
	c := githubHealHost(t, &writes)
	code, out, errOut := run(t, c, nil, false, "pr", "statuses", "abc", "--description")
	want := "build\tsuccess\thttps://ci/2\tbuilt\nlint\tsuccess\thttps://ci/1\tok\n"
	if code != ExitOK || out != want {
		t.Errorf("%d %q %q", code, out, errOut)
	}
}

func TestPRHealOnGitHub(t *testing.T) {
	var writes []string
	c := githubHealHost(t, &writes)
	for _, k := range []struct {
		args      []string
		out, sent string
	}{
		{[]string{"ensure"}, "exists\n", ""},
		{[]string{"add", "4"}, "ok\n", `POST /repos/o/r/issues/4/labels {"labels":["➕healing"]}`},
		{[]string{"remove", "4"}, "ok\n", "DELETE /repos/o/r/issues/4/labels/➕healing"},
		{[]string{"remove", "9"}, "absent\n", ""},
		{[]string{"sweep", "--live", "4"}, "cleared\t4\thealthy\ncleared\t3\tclosed\n", "DELETE /repos/o/r/issues/4/labels/➕healing\nDELETE /repos/o/r/issues/3/labels/➕healing"},
	} {
		writes = nil
		code, out, errOut := run(t, c, nil, false, append([]string{"pr", "heal"}, k.args...)...)
		if code != ExitOK || out != k.out || strings.Join(writes, "\n") != k.sent {
			t.Errorf("%v: %d %q %q %q", k.args, code, out, errOut, writes)
		}
	}
}
