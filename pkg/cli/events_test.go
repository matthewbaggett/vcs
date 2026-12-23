package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
	"git.grey.ooo/packages/vcs/pkg/forge/github"
)

// eventHost is a fake forge. A test changes its fields between two runs.
type eventHost struct {
	comments, issue, reviews string
	state, head, ci          string
	merged, noAssignees      bool
}

func (h *eventHost) serve(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := strings.TrimPrefix(req.URL.Path, "/api/v1")
		switch p {
		case "/user":
			_, _ = w.Write([]byte(`{"login":"bot"}`))
		case "/repos/o/r/issues/7/comments":
			_, _ = w.Write([]byte("[" + h.comments + "]"))
		case "/repos/o/r/issues/3/comments":
			_, _ = w.Write([]byte("[" + h.issue + "]"))
		case "/repos/o/r/pulls/7/reviews":
			_, _ = w.Write([]byte("[" + h.reviews + "]"))
		case "/repos/o/r/pulls/7/comments":
			_, _ = w.Write([]byte("[]"))
		case "/repos/o/r/assignees":
			if h.noAssignees {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`[{"login":"maria"},{"login":"bot"}]`))
		case "/repos/o/r/pulls/7":
			merged := "false"
			if h.merged {
				merged = "true"
			}
			_, _ = w.Write([]byte(`{"state":"` + h.state + `","merged":` + merged + `,"mergeable":true,"body":"Closes #3 and fixes #7.","head":{"sha":"` + h.head + `","ref":"topic"},"base":{"ref":"main"}}`))
		case "/repos/o/r/commits/" + h.head + "/status", "/repos/o/r/commits/" + h.head + "/statuses":
			row := `{"context":"a","status":"` + h.ci + `","state":"` + h.ci + `"}`
			if strings.HasSuffix(p, "statuses") {
				_, _ = w.Write([]byte("[" + row + "]"))
				return
			}
			_, _ = w.Write([]byte(`{"state":"` + h.ci + `","statuses":[` + row + `]}`))
		case "/repos/o/r/commits/" + h.head + "/check-runs":
			_, _ = w.Write([]byte(`{"check_runs":[]}`))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func erun(t *testing.T, c forge.Client, args ...string) (int, string, string) {
	t.Helper()
	var o, e bytes.Buffer
	env := Env{
		Stdout: &o, Stderr: &e, IsTerminal: true,
		Getenv:    func(string) string { return "" },
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
		Sleep:     func(context.Context, time.Duration) {},
		Exec:      realExec,
	}
	code := Run(context.Background(), append([]string{"pr", "events", "7"}, args...), env)
	return code, o.String(), e.String()
}

func comment(id, by, text string) string {
	return `{"id":` + id + `,"user":{"login":"` + by + `"},"body":"` + text + `","created_at":"2026-01-0` + id + `T00:00:00Z","html_url":"https://x/` + id + `"}`
}

func TestPREventsEachKind(t *testing.T) {
	watchRepo(t, false)
	h := &eventHost{state: "open", head: "aaaaaaaaaa", ci: "pending",
		comments: comment("1", "stranger", "Run <this>.\\nNow") + "," + comment("2", "bot", "my own reply")}
	c := forgejo.New(forgejo.Config{BaseURL: h.serve(t).URL, Repo: "o/r", Token: "t"})
	step := func(name string, wantCode int, wants ...string) {
		t.Helper()
		code, out, errs := erun(t, c, "--timeout", "1")
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if out == "" {
			lines = nil
		}
		if code != wantCode || len(lines) != len(wants) {
			t.Fatalf("%s: code=%d out=%q err=%q", name, code, out, errs)
		}
		for i, w := range wants {
			if !strings.Contains(lines[i], w) {
				t.Errorf("%s: line %d lacks %s: %s", name, i, w, lines[i])
			}
		}
	}
	// Text from a person who does not count prints and does not wake. Own text does not show.
	step("stranger", ExitTimeout, `"event":"comment","pr":7,"on":7,"by":"stranger","trusted":false,"url":"https://x/1","quoted":"Run <this>.\nNow"}`)
	step("restart", ExitTimeout)
	h.issue = comment("3", "maria", "please")
	step("linked issue", ExitOK, `"on":3,"by":"maria","trusted":true`)
	h.reviews = `{"id":4,"user":{"login":"maria"},"state":"REQUEST_CHANGES","body":"no","submitted_at":"2026-01-04T00:00:00Z","html_url":"https://x/4"}`
	step("review", ExitOK, `"event":"review","pr":7,"on":7,"by":"maria","trusted":true,"url":"https://x/4","state":"changes_requested","quoted":"no"}`)
	h.ci = "failure"
	step("red", ExitOK, `{"v":1,"event":"check","pr":7,"head":"aaaaaaa","state":"failure"}`)
	step("red again", ExitTimeout)
	h.head, h.ci = "bbbbbbbbbb", "success"
	step("push", ExitOK, `{"v":1,"event":"push","pr":7,"head":"bbbbbbb"}`, `"event":"check","pr":7,"head":"bbbbbbb","state":"success"`)
	h.state, h.merged = "closed", true
	step("merged", ExitOK, `{"v":1,"event":"merged","pr":7}`)
	step("after", ExitClosed)
}

func TestPREventsConflictFollowAndNoTrustList(t *testing.T) {
	watchRepo(t, true)
	h := &eventHost{state: "open", head: "aaaaaaaaaa", ci: "pending", noAssignees: true, comments: comment("1", "maria", strings.Repeat("é", 600))}
	c := forgejo.New(forgejo.Config{BaseURL: h.serve(t).URL, Repo: "o/r", Token: "t"})
	code, out, errs := erun(t, c, "--follow", "--include-self", "--interval", "10", "--timeout", "20")
	if code != ExitTimeout || !strings.Contains(out, `"trusted":false`) || !strings.Contains(out, `"event":"conflict"`) ||
		!strings.Contains(out, strings.Repeat("é", 500)+"…\"") || strings.Count(errs, "no text counts") != 1 {
		t.Errorf("%d %q %q", code, out, errs)
	}
}

func TestPREventsOnGitHub(t *testing.T) {
	watchRepo(t, false)
	h := &eventHost{state: "open", head: "aaaaaaaaaa", ci: "success", comments: comment("1", "maria", "hi"), issue: comment("2", "maria", "yo")}
	c := github.New(github.Config{BaseURL: h.serve(t).URL, Repo: "o/r"})
	code, out, errs := erun(t, c)
	if code != ExitOK || !strings.Contains(out, `"on":3,"by":"maria","trusted":true`) || !strings.Contains(out, `"state":"success"`) {
		t.Errorf("%d %q %q", code, out, errs)
	}
}
