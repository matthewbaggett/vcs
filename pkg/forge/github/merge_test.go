package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// merger is a fake GitHub for one pull request, number 7.
type merger struct {
	head       string // the JSON of the head
	merged     bool
	mergeCode  int
	deleteCode int
	calls      []string
}

func (m *merger) client(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		m.calls = append(m.calls, strings.TrimSpace(req.Method+" "+req.URL.EscapedPath()+" "+string(body)))
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/repos/o/r/pulls/7":
			merged := "false"
			if m.merged {
				merged = "true"
			}
			_, _ = w.Write([]byte(`{"merged":` + merged + `,"head":` + m.head + `}`))
		case req.Method == http.MethodPut && req.URL.Path == "/repos/o/r/pulls/7/merge":
			if m.mergeCode != 0 {
				w.WriteHeader(m.mergeCode)
				_, _ = w.Write([]byte(`{"message":"Pull Request is not mergeable"}`))
				return
			}
			m.merged = true
			_, _ = w.Write([]byte(`{"merged":true}`))
		case req.Method == http.MethodDelete:
			if m.deleteCode != 0 {
				w.WriteHeader(m.deleteCode)
				msg := "Reference is protected"
				if m.deleteCode == http.StatusUnprocessableEntity {
					msg = "Reference does not exist"
				}
				_, _ = w.Write([]byte(`{"message":"` + msg + `"}`))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "x", HTTP: srv.Client()})
}

const sameRepo = `{"ref":"feature/a#1","repo":{"full_name":"O/r"}}`

func TestPRMergeMethods(t *testing.T) {
	for in, want := range map[string]string{"": "merge", "merge": "merge", "rebase": "rebase", "squash": "squash"} {
		m := &merger{head: sameRepo}
		if err := m.client(t).PRMerge(context.Background(), 7, forge.PRMerge{Method: in}); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got := strings.Join(m.calls, "\n"); got != `PUT /repos/o/r/pulls/7/merge {"merge_method":"`+want+`"}` {
			t.Errorf("%q: %s", in, got)
		}
	}
	m := &merger{head: sameRepo}
	err := m.client(t).PRMerge(context.Background(), 7, forge.PRMerge{Method: "rebase-merge"})
	if err == nil || !strings.Contains(err.Error(), "merge, rebase, or squash") || len(m.calls) != 0 {
		t.Errorf("rebase-merge: %v %v", err, m.calls)
	}
}

func TestPRMergeDeleteBranch(t *testing.T) {
	for _, c := range []struct {
		name, head string
		deleteCode int
		deletes    bool
		kept       string
	}{
		{"same repository", sameRepo, 0, true, ""},
		{"gone at the merge", sameRepo, http.StatusUnprocessableEntity, true, ""},
		{"protected", sameRepo, http.StatusForbidden, true, "Reference is protected"},
		{"fork", `{"ref":"main","repo":{"full_name":"other/r"}}`, 0, false, "it is in a fork"},
		{"deleted fork", `{"ref":"main","repo":null}`, 0, false, "it is in a fork"},
	} {
		m := &merger{head: c.head, deleteCode: c.deleteCode}
		err := m.client(t).PRMerge(context.Background(), 7, forge.PRMerge{DeleteBranch: true})
		var kept *forge.BranchKept
		switch {
		case c.kept == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.kept != "" && (!errors.As(err, &kept) || !strings.Contains(err.Error(), c.kept)):
			t.Errorf("%s: %v", c.name, err)
		}
		calls := strings.Join(m.calls, "\n")
		if got := strings.Contains(calls, "DELETE /repos/o/r/git/refs/heads/feature/a%231"); got != c.deletes {
			t.Errorf("%s: %s", c.name, calls)
		}
	}
}

func TestPRMergeRefused(t *testing.T) {
	m := &merger{head: sameRepo, mergeCode: http.StatusMethodNotAllowed}
	err := m.client(t).PRMerge(context.Background(), 7, forge.PRMerge{DeleteBranch: true})
	if err == nil || !strings.Contains(err.Error(), "Pull Request is not mergeable") {
		t.Errorf("refused: %v", err)
	}
	if calls := strings.Join(m.calls, "\n"); strings.Contains(calls, "DELETE") {
		t.Errorf("a refused merge deleted a branch: %s", calls)
	}
	m.merged = true
	if err := m.client(t).PRMerge(context.Background(), 7, forge.PRMerge{}); err == nil || err.Error() != "pull request 7 is merged already" {
		t.Errorf("merged before: %v", err)
	}
}

// A failed read of the head stops before the merge.
func TestPRMergeStopsWhenTheHeadCannotBeRead(t *testing.T) {
	m := &merger{head: `{}`}
	if err := m.client(t).PRMerge(context.Background(), 7, forge.PRMerge{DeleteBranch: true}); err == nil || len(m.calls) != 1 {
		t.Errorf("%v %v", err, m.calls)
	}
}
