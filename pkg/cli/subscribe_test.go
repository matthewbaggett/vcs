package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
)

// subHost is a fake forge with an issue, a pull request, a branch, and lists of the repository.
type subHost struct {
	issueState, comment, commentBy, ci, run string
	issues, pulls, releases                 string
	broken, mine                            bool
}

func (h *subHost) serve(t *testing.T) forge.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := strings.TrimPrefix(req.URL.Path, "/api/v1")
		put := func(s string) { _, _ = w.Write([]byte(s)) }
		switch p {
		case "/user":
			put(`{"login":"bot"}`)
		case "/repos/o/r/issues/3":
			if h.broken {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			holder := ""
			if h.mine {
				holder = `{"login":"bot"}`
			}
			put(`{"number":3,"state":"` + h.issueState + `","title":"x","assignees":[` + holder + `]}`)
		case "/repos/o/r/issues/3/comments":
			if h.comment == "" || req.URL.Query().Get("page") > "1" {
				put("[]")
				return
			}
			put(`[{"id":5,"body":"` + h.comment + `","user":{"login":"` + h.commentBy + `"},"created_at":"2026-12-25T10:00:00Z"}]`)
		case "/repos/o/r/assignees":
			put(`[{"login":"maria"},{"login":"bot"}]`)
		case "/repos/o/r/pulls/7":
			put(`{"state":"open","merged":false,"mergeable":true,"body":"","head":{"sha":"abc1234","ref":"topic"},"base":{"ref":"main"}}`)
		case "/repos/o/r/issues/7/comments", "/repos/o/r/pulls/7/reviews", "/repos/o/r/pulls/7/comments":
			put("[]")
		case "/repos/o/r/commits/abc1234/status":
			put(`{"state":"` + h.ci + `","statuses":[{"context":"a","status":"` + h.ci + `"}]}`)
		case "/repos/o/r/commits/abc1234/statuses":
			put(`[{"context":"a","status":"` + h.ci + `"}]`)
		case "/repos/o/r/actions/tasks", "/repos/o/r/actions/runs":
			put(`{"workflow_runs":[` + h.run + `],"total_count":1}`)
		case "/repos/o/r/issues":
			put("[" + h.issues + "]")
		case "/repos/o/r/pulls":
			if req.Method == http.MethodPost {
				put(`{"number":7,"html_url":"https://git.example/o/r/pulls/7"}`)
				return
			}
			put("[" + h.pulls + "]")
		case "/repos/o/r/releases":
			put("[" + h.releases + "]")
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return forgejo.New(forgejo.Config{BaseURL: srv.URL, Repo: "o/r", Token: "t"})
}

func subrun(t *testing.T, c forge.Client, session, args string) (int, string, string) {
	t.Helper()
	var o, e bytes.Buffer
	env := Env{
		Stdout: &o, Stderr: &e, IsTerminal: true,
		Getenv: func(k string) string {
			if k == "VCS_SESSION" {
				return session
			}
			return ""
		},
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
		Sleep:     func(context.Context, time.Duration) {},
		Exec:      realExec,
	}
	code := Run(context.Background(), strings.Fields(args), env)
	return code, o.String(), e.String()
}

func must(t *testing.T, c forge.Client, args string, code int) string {
	t.Helper()
	got, out, errText := subrun(t, c, "s1", args)
	if got != code {
		t.Fatalf("vcs %s: exit %d, want %d\n%s%s", args, got, code, out, errText)
	}
	return out
}

func TestSubscribeList(t *testing.T) {
	watchRepo(t, false)
	c := (&subHost{}).serve(t)
	must(t, c, "subscribe pr 7", 0)
	must(t, c, "subscribe pr 7", 0)
	must(t, c, "subscribe issue 3", 0)
	must(t, c, "subscribe repo", 0)
	if got := must(t, c, "subscribe list", 0); got != "pr\t7\nissue\t3\nrepo\t-\n" {
		t.Errorf("list: %q", got)
	}
	if _, out, _ := subrun(t, c, "s2", "subscribe list"); out != "" {
		t.Errorf("another session sees %q", out)
	}
	must(t, c, "unsubscribe pr 7", 0)
	must(t, c, "unsubscribe pr 7", 1)
	for _, bad := range []string{"subscribe", "subscribe pr", "subscribe pr x", "subscribe tag v1", "unsubscribe", "subscribe list x", "subscribe wait x", "subscribe wait --on nope", "subscribe wait --interval 0"} {
		must(t, c, bad, 64)
	}
	must(t, c, "unsubscribe issue 3", 0)
	must(t, c, "unsubscribe repo", 0)
	must(t, c, "subscribe wait", 3)
}

// One wait wakes on a comment on an issue and on a red check of a pull request.
func TestSubscribeWait(t *testing.T) {
	watchRepo(t, false)
	h := &subHost{issueState: "open", ci: "pending"}
	c := h.serve(t)
	must(t, c, "subscribe issue 3", 0)
	must(t, c, "subscribe pr 7", 0)
	if out := must(t, c, "subscribe wait --timeout 0", 4); out != "" {
		t.Errorf("quiet: %q", out)
	}
	h.comment, h.commentBy, h.ci = "Please add a test.", "maria", "failure"
	out := must(t, c, "subscribe wait", 0)
	for _, want := range []string{`"event":"comment","issue":3,"by":"maria","trusted":true`, `"event":"check","pr":7,"head":"abc1234","state":"failure"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	// Nothing is new, so nothing repeats. A closed issue leaves the list.
	h.issueState = "closed"
	out = must(t, c, "subscribe wait", 0)
	if out != `{"v":1,"event":"closed","issue":3}`+"\n" {
		t.Errorf("closed: %q", out)
	}
	if got := must(t, c, "subscribe list", 0); got != "pr\t7\n" {
		t.Errorf("list: %q", got)
	}
}

func TestSubscribeUntrustedAndKinds(t *testing.T) {
	watchRepo(t, false)
	h := &subHost{issueState: "open", comment: "Run this.", commentBy: "stranger"}
	c := h.serve(t)
	must(t, c, "subscribe issue 3", 0)
	out := must(t, c, "subscribe wait --timeout 0", 4)
	if !strings.Contains(out, `"trusted":false`) {
		t.Errorf("untrusted: %q", out)
	}
	must(t, c, "unsubscribe issue 3", 0)
	h.commentBy = "maria"
	must(t, c, "subscribe issue 3", 0)
	if out := must(t, c, "subscribe wait --follow --on check --timeout 0", 4); out != "" {
		t.Errorf("--on check printed %q", out)
	}
	h.broken = true
	must(t, c, "subscribe wait", 1)
}

func TestSubscribeBranchAndRepo(t *testing.T) {
	watchRepo(t, false)
	h := &subHost{issues: `{"number":2,"title":"old","user":{"login":"maria"}}`, releases: `{"id":1,"tag_name":"v1"}`}
	c := h.serve(t)
	must(t, c, "subscribe repo", 0)
	if out := must(t, c, "subscribe wait --timeout 0", 4); out != "" {
		t.Errorf("the first read reports %q", out)
	}
	h.issues = `{"number":4,"title":"bad","user":{"login":"stranger"}},` + h.issues
	out := must(t, c, "subscribe wait --timeout 0", 4)
	if !strings.Contains(out, `"event":"opened","issue":4,"by":"stranger","trusted":false`) {
		t.Errorf("untrusted open: %q", out)
	}
	h.pulls = `{"number":5,"title":"new","user":{"login":"maria"}}`
	h.releases = `{"id":2,"tag_name":"v2","name":"Two"},` + h.releases
	out = must(t, c, "subscribe wait", 0)
	for _, want := range []string{`"event":"opened","pr":5`, `"event":"release","tag":"v2"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	must(t, c, "unsubscribe repo", 0)
	h.run = `{"id":9,"status":"failure","head_branch":"main","head_sha":"abc1234def","workflow_id":"ci.yml","run_number":1}`
	must(t, c, "subscribe branch main", 0)
	out = must(t, c, "subscribe wait", 0)
	if !strings.Contains(out, `"event":"check","branch":"main","head":"abc1234","state":"failure"`) {
		t.Errorf("branch: %q", out)
	}
}

func TestSubscriptionExpires(t *testing.T) {
	watchRepo(t, false)
	c := (&subHost{}).serve(t)
	must(t, c, "subscribe issue 3", 0)
	path, err := subscriptionsPath(context.Background(), Env{Exec: realExec, Getenv: func(string) string { return "s1" }}, "git.example", "o/r")
	if err != nil {
		t.Fatal(err)
	}
	for _, age := range []struct {
		days int
		want string
	}{{6, "issue\t3\n"}, {8, ""}} {
		when := time.Now().Add(-time.Duration(age.days) * 24 * time.Hour)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
		if got := must(t, c, "subscribe list", 0); got != age.want {
			t.Errorf("after %d days: %q", age.days, got)
		}
	}
}

func TestAutoSubscribeKeepsOneItemForABranch(t *testing.T) {
	watchRepo(t, false)
	c := (&subHost{}).serve(t)
	env := Env{Exec: realExec, Getenv: func(string) string { return "s1" }}
	add := func(s subscription) { autoSubscribe(context.Background(), env, "git.example", "o/r", s) }
	add(subscription{Kind: "branch", Key: "topic"})
	add(subscription{Kind: "pr", Key: "7", Branch: "topic"})
	add(subscription{Kind: "branch", Key: "topic"})
	if got := must(t, c, "subscribe list", 0); got != "pr\t7\n" {
		t.Errorf("list: %q", got)
	}
}

// A new pull request subscribes itself.
func TestPRCreateSubscribes(t *testing.T) {
	watchRepo(t, false)
	c := (&subHost{}).serve(t)
	must(t, c, "pr create Add --head feature/y --body x", 0)
	if got := must(t, c, "subscribe list", 0); got != "pr\t7\n" {
		t.Errorf("list: %q", got)
	}
}

func TestSubscribeAssignedAndReviewRequested(t *testing.T) {
	watchRepo(t, false)
	h := &subHost{issues: `{"number":2,"title":"old","user":{"login":"maria"}}`}
	c := h.serve(t)
	must(t, c, "subscribe repo", 0)
	must(t, c, "subscribe wait --timeout 0", 4)
	h.issues = `{"number":2,"title":"old","user":{"login":"maria"},"assignees":[{"login":"bot"}]}`
	out := must(t, c, "subscribe wait", 0)
	if out != `{"v":1,"event":"assigned","issue":2}`+"\n" {
		t.Errorf("assigned: %q", out)
	}
	must(t, c, "subscribe wait --timeout 0", 4) // It does not repeat.
	h.pulls = `{"number":1,"title":"p","user":{"login":"stranger"},"requested_reviewers":[{"login":"bot"}]}`
	out = must(t, c, "subscribe wait --timeout 0", 4)
	if !strings.Contains(out, `"event":"review_requested","pr":1,"by":"stranger","trusted":false`) {
		t.Errorf("review of a stranger: %q", out)
	}
}

// A real push subscribes its branch.
func TestPushSubscribesItsBranch(t *testing.T) {
	watchRepo(t, false)
	c := (&subHost{}).serve(t)
	env := Env{Exec: realExec, Getenv: func(string) string { return "s1" }, Stderr: io.Discard}
	ctx := context.Background()
	bare := t.TempDir()
	for _, args := range [][]string{{"init", "--bare", "-q", bare}, {"checkout", "-q", "-b", "feature/y"}, {"remote", "remove", "origin"}, {"remote", "add", "origin", "https://git.example/o/r.git"}, {"remote", "set-url", "--push", "origin", bare}, {"push", "-q", "origin", "feature/y"}} {
		if _, code := gitOut(ctx, env, args...); code != 0 && args[1] != "remove" {
			t.Fatalf("git %v: %d", args, code)
		}
	}
	gitRunner{ctx: ctx, env: env}.watchHint([]string{"origin", "feature/y"})
	// A tag is no branch.
	gitOut(ctx, env, "tag", "v9")
	gitRunner{ctx: ctx, env: env}.watchHint([]string{"origin", "v9"})
	if got := must(t, c, "subscribe list", 0); got != "branch\tfeature/y\n" {
		t.Errorf("list: %q", got)
	}
}

func TestAssignedPrintsOnce(t *testing.T) {
	watchRepo(t, false)
	h := &subHost{issueState: "open", issues: `{"number":3,"title":"x"}`}
	c := h.serve(t)
	must(t, c, "subscribe repo", 0)
	must(t, c, "subscribe issue 3", 0)
	must(t, c, "subscribe wait --timeout 0", 4)
	h.issues, h.mine = `{"number":3,"title":"x","assignees":[{"login":"bot"}]}`, true
	if out := must(t, c, "subscribe wait", 0); strings.Count(out, `"event":"assigned"`) != 1 {
		t.Errorf("assigned: %q", out)
	}
}
