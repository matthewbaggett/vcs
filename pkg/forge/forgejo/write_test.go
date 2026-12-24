package forgejo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

type recorder struct {
	mu    sync.Mutex
	posts []string
}

func (r *recorder) add(s string) { r.mu.Lock(); r.posts = append(r.posts, s); r.mu.Unlock() }

func rerunServer(t *testing.T, rec *recorder, loggedIn bool) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/repos/o/r/actions/runs":
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write(fixture(t, "runs1.json"))
			} else {
				_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
			}
		case strings.HasSuffix(r.URL.Path, "/actions/runs/103/jobs"):
			_, _ = w.Write([]byte(`[{"id":1,"name":"a","status":"success","runs_on":["x"]},{"id":2,"name":"b","status":"failure","runs_on":["x"]},{"id":3,"name":"c","status":"failure","runs_on":["x"]}]`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/rerun"):
			if c, err := r.Cookie("i_like_gitea"); err != nil || c.Value != "good" || !loggedIn {
				w.Header().Set("Location", "/user/login")
				w.WriteHeader(http.StatusSeeOther)
				return
			}
			if r.Header.Get("Origin") == "" || r.Header.Get("Sec-Fetch-Site") != "same-origin" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			rec.add(r.URL.Path)
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok", Cookie: "good"})
}

func TestRerunWholeRun(t *testing.T) {
	rec := &recorder{}
	c := rerunServer(t, rec, true)
	if err := c.CIRerun(context.Background(), 103, false); err != nil {
		t.Fatal(err)
	}
	if len(rec.posts) != 1 || rec.posts[0] != "/o/r/actions/runs/30/rerun" {
		t.Errorf("posts = %v", rec.posts)
	}
}

func TestRerunFailedJobsOnly(t *testing.T) {
	rec := &recorder{}
	c := rerunServer(t, rec, true)
	if err := c.CIRerun(context.Background(), 103, true); err != nil {
		t.Fatal(err)
	}
	want := []string{"/o/r/actions/runs/30/jobs/1/rerun", "/o/r/actions/runs/30/jobs/2/rerun"}
	if strings.Join(rec.posts, ",") != strings.Join(want, ",") {
		t.Errorf("posts = %v", rec.posts)
	}
}

func TestRerunNeedsSession(t *testing.T) {
	rec := &recorder{}
	c := rerunServer(t, rec, false)
	if err := c.CIRerun(context.Background(), 103, false); !errors.Is(err, forge.ErrNoSession) {
		t.Errorf("rejected cookie: %v", err)
	}
	c.cfg.Cookie = ""
	if err := c.CIRerun(context.Background(), 103, false); !errors.Is(err, forge.ErrNoSession) {
		t.Errorf("no cookie: %v", err)
	}
	if err := c.CIRerun(context.Background(), 999, false); !errors.Is(err, forge.ErrNotFound) && !errors.Is(err, forge.ErrNoSession) {
		t.Errorf("unknown run: %v", err)
	}
}

func TestAttachAndComment(t *testing.T) {
	var gotName, gotBody, gotAuth, commentBody string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		switch {
		case strings.HasSuffix(r.URL.Path, "/issues/7/assets"):
			gotName = r.URL.Query().Get("name")
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				return
			}
			f, _, _ := r.FormFile("attachment")
			b, _ := io.ReadAll(f)
			gotBody = string(b)
			_, _ = w.Write([]byte(`{"browser_download_url":"https://git.example/attachments/abc"}`))
		case strings.HasSuffix(r.URL.Path, "/issues/7/comments"):
			b, _ := io.ReadAll(r.Body)
			commentBody = string(b)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":55,"html_url":"https://git.example/o/r/issues/7#issuecomment-55"}`))
		}
	})
	file := filepath.Join(t.TempDir(), "shot one.png")
	if err := os.WriteFile(file, []byte("PNGDATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	assets, err := c.Attach(context.Background(), 7, []string{file})
	if err != nil || len(assets) != 1 || assets[0].URL != "https://git.example/attachments/abc" {
		t.Fatalf("assets=%+v err=%v", assets, err)
	}
	if gotName != "shot one.png" || gotBody != "PNGDATA" || gotAuth != "token tok" {
		t.Errorf("name=%q body=%q auth=%q", gotName, gotBody, gotAuth)
	}
	id, addr, err := c.Comment(context.Background(), 7, "hi")
	if err != nil || commentBody != `{"body":"hi"}` || id != 55 || !strings.HasSuffix(addr, "#issuecomment-55") {
		t.Errorf("comment: %q %d %q %v", commentBody, id, addr, err)
	}
	if _, err := c.Attach(context.Background(), 7, []string{"/no/such/file"}); err == nil {
		t.Error("missing file should fail")
	}
}

func TestCreatePR(t *testing.T) {
	var got map[string]string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/pulls") {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"number":9,"html_url":"https://git.example/o/r/pulls/9"}`))
	})
	n, addr, err := c.CreatePR(context.Background(), forge.NewPR{Title: "Add it", Body: "b", Head: "feature/x", Base: "main", Draft: true})
	if err != nil || n != 9 || addr != "https://git.example/o/r/pulls/9" {
		t.Fatalf("n=%d addr=%q err=%v", n, addr, err)
	}
	if got["title"] != "WIP: Add it" || got["head"] != "feature/x" || got["base"] != "main" {
		t.Errorf("payload %v", got)
	}
}

func TestCreateIssueAndReady(t *testing.T) {
	var patched, issue map[string]string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/issues"):
			if err := json.Unmarshal(b, &issue); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"number":4,"html_url":"https://git.example/o/r/issues/4"}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/pulls/3"):
			_, _ = w.Write([]byte(`{"title":"WIP: Add it"}`))
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/pulls/3"):
			if err := json.Unmarshal(b, &patched); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	n, addr, err := c.CreateIssue(context.Background(), "T", "B")
	if err != nil || n != 4 || addr == "" || issue["title"] != "T" || issue["body"] != "B" {
		t.Fatalf("issue: n=%d addr=%q err=%v got=%v", n, addr, err, issue)
	}
	if err := c.PRReady(context.Background(), 3); err != nil || patched["title"] != "Add it" {
		t.Fatalf("ready: err=%v patched=%v", err, patched)
	}
}

func TestPREditKeepsDraft(t *testing.T) {
	var patched map[string]string
	title := "WIP: Old"
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"title":"` + title + `"}`))
		case http.MethodPatch:
			patched = nil
			if err := json.Unmarshal(b, &patched); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()
	nt, nb := "New", "New body"
	if err := c.PREdit(ctx, 3, forge.PREdit{Title: &nt}); err != nil || patched["title"] != "WIP: New" || len(patched) != 1 {
		t.Fatalf("draft title: err=%v patched=%v", err, patched)
	}
	title = "Old"
	if err := c.PREdit(ctx, 3, forge.PREdit{Title: &nt, Body: &nb}); err != nil || patched["title"] != "New" || patched["body"] != "New body" {
		t.Fatalf("ready title and body: err=%v patched=%v", err, patched)
	}
	nbase := "feature/x"
	if err := c.PREdit(ctx, 3, forge.PREdit{Base: &nbase}); err != nil || patched["base"] != "feature/x" || len(patched) != 1 {
		t.Fatalf("base: err=%v patched=%v", err, patched)
	}
	patched = map[string]string{"x": "y"}
	if err := c.PREdit(ctx, 3, forge.PREdit{}); err != nil || patched["x"] != "y" {
		t.Fatalf("empty edit sent a call: err=%v patched=%v", err, patched)
	}
}

func TestLabels(t *testing.T) {
	var sent []string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, r.Method+" "+r.URL.Path+" "+string(b))
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[{"id":4,"name":"bug","color":"d73a4a","description":"Broken"}]`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	ctx := context.Background()
	ls, err := c.LabelList(ctx)
	if err != nil || len(ls) != 1 || ls[0].ID != 4 || ls[0].Color != "d73a4a" {
		t.Fatalf("list: %v %v", ls, err)
	}
	if err := c.LabelCreate(ctx, "wip", "aabbcc", "Work"); err != nil {
		t.Fatal(err)
	}
	if err := c.LabelRename(ctx, 4, "defect"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent[1], `"color":"#aabbcc"`) || !strings.HasPrefix(sent[1], "POST ") {
		t.Errorf("create sent %q", sent[1])
	}
	if !strings.HasPrefix(sent[2], "PATCH ") || !strings.HasSuffix(sent[2], "/labels/4 {\"name\":\"defect\"}") {
		t.Errorf("rename sent %q", sent[2])
	}
}

func TestPRMerge(t *testing.T) {
	var posted map[string]any
	merged := false
	refuse := false
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pulls/9/merge"):
			if refuse {
				w.WriteHeader(http.StatusMethodNotAllowed)
				_, _ = w.Write([]byte(`{"message":"not mergeable"}`))
				return
			}
			b, _ := io.ReadAll(r.Body)
			posted = nil
			if err := json.Unmarshal(b, &posted); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/pulls/9"):
			_, _ = fmt.Fprintf(w, `{"merged":%v}`, merged)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()
	if err := c.PRMerge(ctx, 9, forge.PRMerge{}); err != nil || posted["Do"] != "merge" || len(posted) != 1 {
		t.Fatalf("default: err=%v posted=%v", err, posted)
	}
	if err := c.PRMerge(ctx, 9, forge.PRMerge{Method: "squash", DeleteBranch: true}); err != nil || posted["Do"] != "squash" || posted["delete_branch_after_merge"] != true {
		t.Fatalf("squash: err=%v posted=%v", err, posted)
	}
	refuse = true
	if err := c.PRMerge(ctx, 9, forge.PRMerge{}); err == nil || strings.Contains(err.Error(), "merged already") {
		t.Fatalf("refused: err=%v", err)
	}
	merged = true
	if err := c.PRMerge(ctx, 9, forge.PRMerge{}); err == nil || !strings.Contains(err.Error(), "merged already") {
		t.Fatalf("merged already: err=%v", err)
	}
}

func TestMilestones(t *testing.T) {
	var posted map[string]string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/milestones"):
			if r.URL.Query().Get("state") != "all" && r.URL.Query().Get("state") != "open" {
				t.Errorf("state %q", r.URL.Query().Get("state"))
			}
			_, _ = w.Write([]byte(`[{"id":2,"title":"v1","state":"open","open_issues":3,"closed_issues":1,"due_on":"2026-12-01T00:00:00Z","description":"First"},{"id":3,"title":"v0","state":"closed","open_issues":0,"closed_issues":5,"due_on":null,"description":""}]`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/milestones/2"):
			_, _ = w.Write([]byte(`{"id":2,"title":"v1","state":"open","open_issues":3,"closed_issues":1,"due_on":"2026-12-01T00:00:00Z","description":"First"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/milestones"):
			b, _ := io.ReadAll(r.Body)
			posted = nil
			if err := json.Unmarshal(b, &posted); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()
	ms, err := c.MilestoneList(ctx, "open")
	if err != nil || len(ms) != 2 || ms[0].Due != "2026-12-01" || ms[1].Due != "" || ms[0].Open != 3 {
		t.Fatalf("list: %v %v", ms, err)
	}
	if m, err := c.MilestoneView(ctx, "2"); err != nil || m.Title != "v1" {
		t.Fatalf("view by id: %v %v", m, err)
	}
	if m, err := c.MilestoneView(ctx, "v0"); err != nil || m.ID != 3 || m.State != "closed" {
		t.Fatalf("view by title: %v %v", m, err)
	}
	if _, err := c.MilestoneView(ctx, "nope"); !errors.Is(err, forge.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if err := c.MilestoneCreate(ctx, "V1", "", ""); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Fatalf("duplicate: %v", err)
	}
	if err := c.MilestoneCreate(ctx, "v2", "2027-01-31", "Next"); err != nil || posted["title"] != "v2" || posted["due_on"] != "2027-01-31T00:00:00Z" || posted["description"] != "Next" {
		t.Fatalf("create: %v %v", err, posted)
	}
	if err := c.MilestoneCreate(ctx, "v3", "", ""); err != nil || posted["due_on"] != "" {
		t.Fatalf("create no due: %v %v", err, posted)
	}
}

const boardPage = `<div class="project-column" data-id="5">
<span class="project-column-title-label">Doing</span>
<div class="issue-card tw-x" data-issue="90">
<a class="issue-card-title muted" href="/o/r/issues/3">A &amp; B</a>
</div>
<div class="issue-card tw-x" data-issue="91">
<a class="issue-card-title muted" href="/o/r/pulls/4">Other</a>
</div>
<div class="project-column" data-id="6">
<span class="project-column-title-label">Done</span>
`

func TestBoard(t *testing.T) {
	var moved, added string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/o/r/projects" && r.URL.Query().Get("page") == "1":
			_, _ = w.Write([]byte(`<a class="muted tw-break-anywhere" href="/o/r/projects/2">Plan &amp; go</a>`))
		case r.URL.Path == "/o/r/projects":
			_, _ = w.Write([]byte(`<a class="muted tw-break-anywhere" href="/o/r/projects/2">Plan &amp; go</a>`))
		case r.URL.Path == "/o/r/projects/2":
			_, _ = w.Write([]byte(boardPage))
		case r.URL.Path == "/api/v1/repos/o/r/issues/3":
			_, _ = w.Write([]byte(`{"id":90}`))
		case r.URL.Path == "/api/v1/repos/o/r/issues/7":
			_, _ = w.Write([]byte(`{"id":97}`))
		case r.URL.Path == "/o/r/issues/projects":
			added = string(b)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.URL.Path == "/o/r/projects/2/6/move":
			moved = string(b)
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok", Cookie: "sess"})
	ctx := context.Background()
	bs, err := c.BoardList(ctx, false)
	if err != nil || len(bs) != 1 || bs[0].ID != "2" || bs[0].Title != "Plan & go" {
		t.Fatalf("list: %v %v", bs, err)
	}
	cs, err := c.BoardView(ctx, "2")
	if err != nil || len(cs) != 2 || cs[0].Title != "A & B" || cs[0].Column != "Doing" || cs[0].ItemID != "90" || cs[1].Number != 4 {
		t.Fatalf("view: %+v %v", cs, err)
	}
	if err := c.BoardAdd(ctx, "2", []int{3}); err != nil || !strings.Contains(added, "issue_ids=90") {
		t.Fatalf("add: %v %q", err, added)
	}
	// Done has no cards, so its id comes from the page.
	if err := c.BoardMove(ctx, "2", "done", []int{7}); err != nil || moved != `{"issues":[{"issueID":97,"sorting":0}]}` {
		t.Fatalf("move: %v %q", err, moved)
	}
	anon := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok"})
	if err := anon.BoardAdd(ctx, "2", []int{3}); !errors.Is(err, forge.ErrNoSession) {
		t.Errorf("no session: %v", err)
	}
}

func TestIssueEdit(t *testing.T) {
	var calls []string
	var patched map[string]any
	var added map[string]any
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/milestones"):
			_, _ = w.Write([]byte(`[{"id":4,"title":"v1"}]`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/labels"):
			_, _ = w.Write([]byte(`[{"id":10,"name":"bug"},{"id":11,"name":"wip"}]`))
		case r.Method == http.MethodPatch:
			patched = nil
			if err := json.Unmarshal(b, &patched); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/issues/8/labels"):
			added = nil
			if err := json.Unmarshal(b, &added); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/issues/8/labels/11"):
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()
	title, state, ms := "T", "closed", "v1"
	in := forge.IssueEdit{Title: &title, State: &state, Milestone: &ms, AddLabels: []string{"bug"}, RmLabels: []string{"wip"}}
	if err := c.IssueEdit(ctx, 8, in); err != nil {
		t.Fatal(err)
	}
	if patched["title"] != "T" || patched["state"] != "closed" || patched["milestone"] != float64(4) {
		t.Errorf("patched=%v", patched)
	}
	if ids, _ := added["labels"].([]any); len(ids) != 1 || ids[0] != float64(10) {
		t.Errorf("added=%v", added)
	}
	none := "none"
	if err := c.IssueEdit(ctx, 8, forge.IssueEdit{Milestone: &none}); err != nil || patched["milestone"] != float64(0) {
		t.Errorf("clear: err=%v patched=%v", err, patched)
	}
	// An unknown label stops the call before any write.
	calls = nil
	if err := c.IssueEdit(ctx, 8, forge.IssueEdit{Title: &title, AddLabels: []string{"nope"}}); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("unknown label: %v", err)
	}
	for _, call := range calls {
		if !strings.HasPrefix(call, "GET ") {
			t.Errorf("a write ran before the label check: %s", call)
		}
	}
	bad := "ghost"
	if err := c.IssueEdit(ctx, 8, forge.IssueEdit{Milestone: &bad}); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("unknown milestone: %v", err)
	}
}

func TestTimeTracking(t *testing.T) {
	var posted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/o/r/issues/4/times":
			posted = string(b)
			_, _ = w.Write([]byte(`{"id":9}`))
		case r.URL.Path == "/api/v1/repos/o/r/issues/4/times":
			_, _ = w.Write([]byte(`[{"id":1,"user_name":"me","time":3600,"created":"c1","issue":{"number":4}},{"id":2,"user_name":"you","time":60,"created":"c2"}]`))
		case r.URL.Path == "/api/v1/repos/o/r/times":
			_, _ = w.Write([]byte(`[{"id":1,"user_name":"me","time":3600,"created":"c1","issue":{"number":4}}]`))
		case r.URL.Path == "/api/v1/user":
			_, _ = w.Write([]byte(`{"login":"me"}`))
		case r.URL.Path == "/api/v1/user/stopwatches":
			_, _ = w.Write([]byte(`[{"created":"c3","issue_index":4,"repo_owner_name":"o","repo_name":"r","seconds":30}]`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok"})
	ctx := context.Background()
	total, err := c.TimeAdd(ctx, 4, 120)
	if err != nil || total != 3660 || posted != `{"time":120}` {
		t.Fatalf("add: %d %v %q", total, err, posted)
	}
	es, err := c.TimeList(ctx, 4, true)
	if err != nil || len(es) != 1 || es[0].User != "me" || es[0].Issue != 4 {
		t.Fatalf("mine: %+v %v", es, err)
	}
	if es, err := c.TimeList(ctx, 0, false); err != nil || len(es) != 1 {
		t.Fatalf("repo: %+v %v", es, err)
	}
	ws, err := c.StopwatchList(ctx)
	if err != nil || len(ws) != 1 || ws[0].Repo != "o/r" || ws[0].Seconds != 30 {
		t.Fatalf("stopwatch: %+v %v", ws, err)
	}
}

func TestBranchRename(t *testing.T) {
	var sent string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = r.Method + " " + r.URL.EscapedPath() + " " + string(b)
		_, _ = w.Write([]byte(`{}`))
	})
	if err := c.BranchRename(context.Background(), "feature/old", "feature/new"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sent, "PATCH ") || !strings.HasSuffix(sent, "/branches/feature%2Fold {\"name\":\"feature/new\"}") {
		t.Errorf("sent %q", sent)
	}
}

func TestCookieNameFollowsTheConfig(t *testing.T) {
	if n := New(Config{BaseURL: "http://x", Repo: "o/r"}).cookieName(); n != "i_like_gitea" {
		t.Errorf("default: %q", n)
	}
	if n := New(Config{BaseURL: "http://x", Repo: "o/r", CookieName: "i_like_forgejo"}).cookieName(); n != "i_like_forgejo" {
		t.Errorf("set: %q", n)
	}
}

func TestStopwatchRoutes(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		if r.URL.Path == "/api/v1/repos/o/r/issues/9/stopwatch/stop" {
			http.Error(w, "no stopwatch", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok"})
	ctx := context.Background()
	for _, call := range []func(context.Context, int) error{c.StopwatchStart, c.StopwatchStop, c.StopwatchCancel} {
		if err := call(ctx, 4); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"POST /api/v1/repos/o/r/issues/4/stopwatch/start token tok",
		"POST /api/v1/repos/o/r/issues/4/stopwatch/stop token tok",
		"DELETE /api/v1/repos/o/r/issues/4/stopwatch/delete token tok",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls: %v", got)
	}
	var fe *forge.Error
	if err := c.StopwatchStop(ctx, 9); !errors.As(err, &fe) || fe.Status != http.StatusConflict {
		t.Errorf("conflict: %v", err)
	}
}
