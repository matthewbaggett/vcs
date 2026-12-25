package gitea

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
)

func server(t *testing.T, calls *[]string, routes map[string]string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1/repos/o/r/")
		*calls = append(*calls, key)
		if body, ok := routes[key]; ok {
			if r.URL.Query().Get("page") > "1" {
				body = "[]"
			}
			_, _ = w.Write([]byte(body))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return New(forgejo.Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok"})
}

func TestCommitStatusesTakesAPullRequestNumber(t *testing.T) {
	var calls []string
	c := server(t, &calls, map[string]string{
		"GET pulls/2":              `{"state":"open","head":{"sha":"abc"},"base":{"ref":"main"}}`,
		"GET commits/abc/statuses": `[{"id":1,"context":"ci","status":"success"}]`,
	})
	rows, err := c.CommitStatuses(context.Background(), "2")
	if err != nil || len(rows) != 1 || rows[0].Context != "ci" {
		t.Errorf("by number: %v %v", rows, err)
	}
	if rows, err := c.CommitStatuses(context.Background(), "abc"); err != nil || len(rows) != 1 {
		t.Errorf("by commit: %v %v", rows, err)
	}
	if _, err := c.CommitStatuses(context.Background(), "nothing"); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("no such commit: %v", err)
	}
	if _, err := c.CommitStatuses(context.Background(), "9"); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("no such pull request: %v", err)
	}
}

func TestInlineDeleteUsesTheCommentRoute(t *testing.T) {
	var calls []string
	c := server(t, &calls, map[string]string{
		"GET pulls/4/reviews":            `[{"id":1,"comments_count":1}]`,
		"GET pulls/4/reviews/1/comments": `[{"id":23}]`,
		"DELETE issues/comments/23":      ``,
	})
	if err := c.InlineDelete(context.Background(), 4, 23); err != nil {
		t.Fatal(err)
	}
	if got := calls[len(calls)-1]; got != "DELETE issues/comments/23" {
		t.Errorf("last call %q", got)
	}
	calls = nil
	if err := c.InlineDelete(context.Background(), 4, 99); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("another id: %v", err)
	}
	if strings.Contains(strings.Join(calls, " "), "DELETE") {
		t.Errorf("a delete went out for an id of no review: %v", calls)
	}
	if err := c.InlineDelete(context.Background(), 0, 23); err == nil {
		t.Error("no pull request was accepted")
	}
}

func TestCIRerunUsesTheAPI(t *testing.T) {
	var calls []string
	c := server(t, &calls, map[string]string{
		"GET actions/runs/7/jobs":               `{"jobs":[{"id":1,"status":"completed","conclusion":"success"}]}`,
		"GET actions/runs/8/jobs":               `{"jobs":[{"id":2,"status":"completed","conclusion":"failure"}]}`,
		"POST actions/runs/7/rerun":             ``,
		"POST actions/runs/8/rerun-failed-jobs": ``,
	})
	ctx := context.Background()
	if err := c.CIRerun(ctx, 7, false); err != nil {
		t.Error(err)
	}
	if err := c.CIRerun(ctx, 8, true); err != nil {
		t.Error(err)
	}
	calls = nil
	if err := c.CIRerun(ctx, 7, true); err == nil {
		t.Error("a run with no failed job was accepted")
	}
	if strings.Contains(strings.Join(calls, " "), "POST") {
		t.Errorf("a rerun went out: %v", calls)
	}
}
