package forgejo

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

func TestPRReview(t *testing.T) {
	var method, path, sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		method, path, sent = r.Method, r.URL.Path, string(b)
		_, _ = w.Write([]byte(`{"id":9,"html_url":"https://x/pulls/14#issuecomment-9"}`))
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "t"})
	id, addr, err := c.PRReview(context.Background(), 14, forge.NewReview{Event: "request-changes", Body: "Fix.", Path: "a.go", Line: 4, InlineBody: "Rename."})
	if err != nil || id != 9 || addr != "https://x/pulls/14#issuecomment-9" {
		t.Fatalf("%d %q %v", id, addr, err)
	}
	if method != "POST" || path != "/api/v1/repos/o/r/pulls/14/reviews" {
		t.Errorf("sent %s %s", method, path)
	}
	for _, want := range []string{`"event":"REQUEST_CHANGES"`, `"body":"Fix."`, `"path":"a.go"`, `"new_position":4`, `"body":"Rename."`} {
		if !strings.Contains(sent, want) {
			t.Errorf("payload %s lacks %s", sent, want)
		}
	}
	if _, _, err := c.PRReview(context.Background(), 14, forge.NewReview{Event: "merge", Body: "x"}); err == nil {
		t.Error("an unknown event must fail")
	}
}

func TestInlineDeleteGoesThroughTheReview(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v1/repos/o/r/pulls/12/reviews":
			_, _ = w.Write([]byte(`[{"id":3,"comments_count":0},{"id":4,"comments_count":2}]`))
		case r.Method == "GET" && r.URL.Path == "/api/v1/repos/o/r/pulls/12/reviews/4/comments":
			_, _ = w.Write([]byte(`[{"id":70},{"id":71}]`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "t"})
	if err := c.InlineDelete(context.Background(), 12, 71); err != nil {
		t.Fatal(err)
	}
	if last := calls[len(calls)-1]; last != "DELETE /api/v1/repos/o/r/pulls/12/reviews/4/comments/71" {
		t.Errorf("last call %q", last)
	}
	if err := c.InlineDelete(context.Background(), 12, 99); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("an unknown id: %v", err)
	}
	if err := c.InlineDelete(context.Background(), 0, 71); err == nil || !strings.Contains(err.Error(), "--pr") {
		t.Errorf("no pull request number: %v", err)
	}
}
