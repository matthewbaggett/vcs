package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestInlineComments(t *testing.T) {
	var sent []string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, r.Method+" "+r.URL.Path+" "+string(b))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/comments/70":
			_, _ = w.Write([]byte(`{"id":70,"pull_request_url":"https://api.github.com/repos/o/r/pulls/14"}`))
		case r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":71,"html_url":"https://github.com/o/r/pull/14#discussion_r71"}`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	ctx := context.Background()
	if err := c.InlineEdit(ctx, 70, "New"); err != nil {
		t.Fatal(err)
	}
	if err := c.InlineDelete(ctx, 0, 70); err != nil {
		t.Fatal(err)
	}
	id, addr, err := c.ReplyInline(ctx, 70, "Done")
	if err != nil || id != 71 || addr != "https://github.com/o/r/pull/14#discussion_r71" {
		t.Fatalf("reply: %d %q %v", id, addr, err)
	}
	want := []string{
		`PATCH /repos/o/r/pulls/comments/70 {"body":"New"}`,
		`DELETE /repos/o/r/pulls/comments/70 `,
		`GET /repos/o/r/pulls/comments/70 `,
		`POST /repos/o/r/pulls/14/comments/70/replies {"body":"Done"}`,
	}
	for i, w := range want {
		if sent[i] != w {
			t.Errorf("call %d sent %q, want %q", i, sent[i], w)
		}
	}
}

func TestReplyInlineNotInline(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) })
	if _, _, err := c.ReplyInline(context.Background(), 5, "x"); !errors.Is(err, forge.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestThreadResolve(t *testing.T) {
	var sent []string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, r.URL.Path+" "+string(b))
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	ctx := context.Background()
	if err := c.ThreadResolve(ctx, "PRRT_1", true); err != nil {
		t.Fatal(err)
	}
	if err := c.ThreadResolve(ctx, "PRRT_1", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent[0], "resolveReviewThread") || strings.Contains(sent[0], "unresolve") || !strings.Contains(sent[0], `"id":"PRRT_1"`) {
		t.Errorf("resolve sent %q", sent[0])
	}
	if !strings.Contains(sent[1], "unresolveReviewThread") {
		t.Errorf("unresolve sent %q", sent[1])
	}
}

func TestFeedbackCarriesThreads(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/graphql"):
			_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[{"id":"PRRT_9","isResolved":true,"comments":{"nodes":[{"databaseId":70},{"databaseId":71}]}}]}}}}}`))
		case strings.HasSuffix(r.URL.Path, "/pulls/5/comments"):
			_, _ = w.Write([]byte(`[{"id":70,"user":{"login":"ben"},"created_at":"t","path":"a.go","line":4,"body":"Rename."},{"id":72,"user":{"login":"ben"},"created_at":"t","path":"b.go","line":1,"body":"Other."}]`))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	})
	rows, err := c.Feedback(context.Background(), 5)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
	if rows[0].Thread != "PRRT_9" || rows[0].Resolved != "true" {
		t.Errorf("row 0: %+v", rows[0])
	}
	if rows[1].Thread != "-" || rows[1].Resolved != "-" {
		t.Errorf("row 1 has no thread: %+v", rows[1])
	}
}
