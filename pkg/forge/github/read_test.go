package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// lister is a fake GitHub with 101 pull requests and two real issues, over two pages.
func lister(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		switch req.URL.Path {
		case "/repos/o/r/pulls":
			from, to := 101, 2
			if q.Get("page") == "2" {
				from, to = 1, 1
			}
			var rows []string
			for n := from; n >= to; n-- {
				label := "other"
				if n == 1 {
					label = "bug"
				}
				rows = append(rows, fmt.Sprintf(`{"number":%d,"title":"pr %d","state":%q,"head":{"ref":"topic-%d"},"base":{"ref":"main"},"labels":[{"name":%q}]}`, n, n, q.Get("state"), n, label))
			}
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case "/repos/o/r/pulls/101":
			_, _ = w.Write([]byte(`{"mergeable":true}`))
		case "/repos/o/r/pulls/1":
			_, _ = w.Write([]byte(`{"mergeable":null}`))
		case "/repos/o/r/issues":
			_, _ = w.Write([]byte(`[{"number":3,"title":"a PR","state":"open","pull_request":{}},
				{"number":2,"title":"Fix the Retry","state":"open","milestone":{"title":"v1"}},
				{"number":1,"title":"other","state":"open","body":"retry here","labels":[{"name":"bug"}]}]`))
		case "/repos/o/r/issues/2":
			_, _ = w.Write([]byte(`{"id":900,"number":2,"title":"Fix","state":"closed","body":"b","html_url":"https://github.com/o/r/issues/2"}`))
		case "/repos/o/r/issues/2/comments":
			_, _ = w.Write([]byte(`[{"user":{"login":"maria"},"created_at":"2026-12-01T00:00:00Z","body":"hi"}]`))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, Repo: "o/r", HTTP: srv.Client()})
}

func TestPRListReadsEveryPage(t *testing.T) {
	c := lister(t)
	got, err := c.PRList(context.Background(), forge.ListFilter{State: "closed"})
	if err != nil || len(got) != 101 || got[0].Number != 101 || got[100].Number != 1 || got[100].Head != "topic-1" || got[100].Base != "main" {
		t.Fatalf("%d %v", len(got), err)
	}
	got, err = c.PRList(context.Background(), forge.ListFilter{State: "closed", Labels: []string{"bug"}})
	if err != nil || len(got) != 1 || got[0].Number != 1 {
		t.Errorf("label: %v %v", got, err)
	}
}

func TestPRListReadsTheMergeState(t *testing.T) {
	c := lister(t)
	got, err := c.PRList(context.Background(), forge.ListFilter{Limit: 1})
	if err != nil || len(got) != 1 || !got[0].Mergeable {
		t.Errorf("%v %v", got, err)
	}
	// GitHub has not worked out the merge state yet, so it does not count as mergeable.
	got, err = c.PRList(context.Background(), forge.ListFilter{Labels: []string{"bug"}})
	if err != nil || len(got) != 1 || got[0].Mergeable {
		t.Errorf("unknown: %v %v", got, err)
	}
}

func TestIssueListLeavesOutPullRequests(t *testing.T) {
	c := lister(t)
	for _, k := range []struct {
		name string
		f    forge.ListFilter
		want string
	}{
		{"all", forge.ListFilter{}, "2,1"},
		{"query", forge.ListFilter{Query: "RETRY"}, "2,1"},
		{"milestone", forge.ListFilter{Milestone: "v1"}, "2"},
		{"label", forge.ListFilter{Labels: []string{"bug"}}, "1"},
		{"limit", forge.ListFilter{Limit: 1}, "2"},
	} {
		got, err := c.IssueList(context.Background(), k.f)
		var nums []string
		for _, i := range got {
			nums = append(nums, fmt.Sprint(i.Number))
		}
		if s := strings.Join(nums, ","); err != nil || s != k.want {
			t.Errorf("%s: %s %v", k.name, s, err)
		}
	}
}

func TestIssueView(t *testing.T) {
	c := lister(t)
	got, err := c.IssueView(context.Background(), 2)
	if err != nil || got.ID != 900 || got.State != "closed" || got.URL == "" || got.Body != "b" || len(got.Comments) != 1 || got.Comments[0].Author != "maria" {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := c.IssueView(context.Background(), 9); err == nil {
		t.Error("a missing issue must fail")
	}
}
