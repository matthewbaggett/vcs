package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// issueHost is a fake GitHub with one issue, number 5, and keeps each write.
func issueHost(t *testing.T, writes *[]string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			body, _ := io.ReadAll(req.Body)
			*writes = append(*writes, strings.TrimSpace(req.Method+" "+req.URL.EscapedPath()+" "+string(body)))
			_, _ = w.Write([]byte(`{}`))
			return
		}
		page := req.URL.Query().Get("page")
		switch req.URL.Path {
		case "/repos/o/r/labels":
			_, _ = w.Write([]byte(`[{"name":"Bug"},{"name":"to do"},{"name":"old"}]`))
		case "/repos/o/r/milestones":
			_, _ = w.Write([]byte(`[{"title":"v1","number":3}]`))
		case "/repos/o/r/issues/5":
			_, _ = w.Write([]byte(`{"number":5,"labels":[{"name":"to do"}]}`))
		case "/repos/o/r/issues/5/timeline":
			_, _ = w.Write([]byte(`[
				{"id":2,"event":"labeled","created_at":"2026-12-02","actor":{"login":"a"},"label":{"name":"Bug"}},
				{"id":1,"event":"commented","created_at":"2026-12-01","user":{"login":"b"},"body":"hi"},
				{"id":3,"event":"unlabeled","created_at":"2026-12-03","actor":{"login":"a"},"label":{"name":"Bug"}},
				{"id":4,"event":"renamed","created_at":"2026-12-04","actor":{"login":"a"},"rename":{"from":"x","to":"y"}},
				{"event":"committed","sha":"abc","author":{"name":"C","date":"2026-12-05"}},
				{"id":6,"event":"head_ref_force_pushed","created_at":"2026-12-06","commit_id":"def"},
				{"id":7,"event":"referenced","created_at":"2026-12-07","commit_id":"fed"},
				{"id":8,"event":"reviewed","submitted_at":"2026-12-08","user":{"login":"b"}},
				{"id":9,"event":"locked","created_at":"2026-12-09"}]`))
		case "/repos/o/r/issues":
			var rows []string
			switch {
			case req.URL.Query().Get("per_page") == "1":
				rows = []string{`{"number":150}`}
			case page == "1":
				for n := 150; n > 50; n-- {
					pr := ""
					if n%2 == 0 {
						pr = `,"pull_request":{}`
					}
					rows = append(rows, fmt.Sprintf(`{"number":%d,"title":"t","user":{"login":"a"}%s}`, n, pr))
				}
			case page == "2":
				rows = []string{`{"number":49,"title":"old","user":{"login":"a"}}`}
			}
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, Repo: "o/r", HTTP: srv.Client()})
}

func TestIssueEdit(t *testing.T) {
	var writes []string
	c := issueHost(t, &writes)
	title, state, goal := "T", "closed", "v1"
	err := c.IssueEdit(context.Background(), 5, forge.IssueEdit{Title: &title, State: &state, Milestone: &goal, AddLabels: []string{"bug"}, RmLabels: []string{"TO DO", "old"}})
	want := `PATCH /repos/o/r/issues/5 {"milestone":3,"state":"closed","title":"T"}
POST /repos/o/r/issues/5/labels {"labels":["Bug"]}
DELETE /repos/o/r/issues/5/labels/to%20do`
	if got := strings.Join(writes, "\n"); err != nil || got != want {
		t.Errorf("%v\n%s", err, got)
	}
	writes = nil
	none := "none"
	if err := c.IssueEdit(context.Background(), 5, forge.IssueEdit{Milestone: &none}); err != nil || strings.Join(writes, "") != `PATCH /repos/o/r/issues/5 {"milestone":null}` {
		t.Errorf("none: %v %v", err, writes)
	}
}

// An unknown label or milestone stops before any write.
func TestIssueEditUnknownName(t *testing.T) {
	var writes []string
	c := issueHost(t, &writes)
	title, goal := "T", "v9"
	for _, in := range []forge.IssueEdit{
		{Title: &title, AddLabels: []string{"nope"}},
		{Title: &title, RmLabels: []string{"nope"}},
		{Title: &title, Milestone: &goal},
	} {
		if err := c.IssueEdit(context.Background(), 5, in); err == nil || len(writes) != 0 {
			t.Errorf("%+v: %v %v", in, err, writes)
		}
	}
}

func TestIssueTimeline(t *testing.T) {
	var writes []string
	got, err := issueHost(t, &writes).IssueTimeline(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, e := range got {
		rows = append(rows, fmt.Sprintf("%d|%s|%s|%s|%s", e.ID, e.Created, e.Type, e.User, e.Detail))
	}
	want := `1|2026-12-01|comment|b|hi
2|2026-12-02|label|a|+Bug
3|2026-12-03|label|a|-Bug
4|2026-12-04|change_title|a|x -> y
0|2026-12-05|pull_push|C|push abc
6|2026-12-06|pull_push||force-push def
7|2026-12-07|commit_ref||fed
8|2026-12-08|review|b|
9|2026-12-09|locked||`
	if s := strings.Join(rows, "\n"); s != want {
		t.Errorf("\n%s", s)
	}
}

func TestIssuesNewer(t *testing.T) {
	var writes []string
	c := issueHost(t, &writes)
	got, err := c.IssuesNewer(context.Background(), 49, "open", false)
	if err != nil || len(got) != 50 || got[0].Number != 149 || got[0].Kind != "issue" {
		t.Errorf("issues: %d %v", len(got), err)
	}
	got, err = c.IssuesNewer(context.Background(), 148, "all", true)
	if err != nil || len(got) != 2 || got[0].Number != 150 || got[0].Kind != "pr" || got[0].Author != "a" {
		t.Errorf("any: %v %v", got, err)
	}
	if top, err := c.TopIndex(context.Background()); err != nil || top != 150 {
		t.Errorf("top: %d %v", top, err)
	}
}
