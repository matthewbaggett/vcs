package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestPRReview(t *testing.T) {
	var sent string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = r.Method + " " + r.URL.Path + " " + string(b)
		_, _ = w.Write([]byte(`{"id":9,"html_url":"https://github.com/o/r/pull/14#pullrequestreview-9"}`))
	})
	id, addr, err := c.PRReview(context.Background(), 14, forge.NewReview{Event: "approve", Body: "Good.", Path: "a.go", Line: 4, InlineBody: "Nice."})
	if err != nil || id != 9 || !strings.HasSuffix(addr, "pullrequestreview-9") {
		t.Fatalf("%d %q %v", id, addr, err)
	}
	if !strings.HasPrefix(sent, "POST /repos/o/r/pulls/14/reviews ") {
		t.Errorf("sent %s", sent)
	}
	for _, want := range []string{`"event":"APPROVE"`, `"line":4`, `"side":"RIGHT"`, `"path":"a.go"`} {
		if !strings.Contains(sent, want) {
			t.Errorf("payload %s lacks %s", sent, want)
		}
	}
	if _, _, err := c.PRReview(context.Background(), 14, forge.NewReview{Event: "nope"}); err == nil {
		t.Error("an unknown event must fail")
	}
}
