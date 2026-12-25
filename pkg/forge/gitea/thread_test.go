package gitea

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestThreads(t *testing.T) {
	var calls []string
	routes := map[string]string{
		"GET pulls":                        `[{"number":4}]`,
		"GET pulls/4/reviews":              `[{"id":1,"comments_count":2}]`,
		"GET pulls/4/reviews/1/comments":   `[{"id":23,"resolver":{"login":"a"}},{"id":24,"resolver":null}]`,
		"GET issues/4/comments":            `[]`,
		"POST pulls/comments/23/resolve":   ``,
		"POST pulls/comments/23/unresolve": ``,
		"POST pulls/4/comments/23/replies": `{"id":30,"html_url":"u"}`,
	}
	c := server(t, &calls, routes)
	ctx := context.Background()
	for _, resolved := range []bool{true, false} {
		if err := c.ThreadResolve(ctx, "23", resolved); err != nil {
			t.Error(err)
		}
	}
	if err := c.ThreadResolve(ctx, "PRRT_x", true); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("a thread id that is no number: %v", err)
	}
	if id, addr, err := c.ReplyInline(ctx, 23, "yes"); err != nil || id != 30 || addr != "u" {
		t.Errorf("reply: %d %q %v", id, addr, err)
	}
	// The route for comment 24 is absent, as on Gitea 1.26.
	if _, _, err := c.ReplyInline(ctx, 24, "yes"); !errors.Is(err, forge.ErrUnsupported) {
		t.Errorf("no reply route: %v", err)
	}
	if _, _, err := c.ReplyInline(ctx, 99, "yes"); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("no such comment: %v", err)
	}
	rows, err := c.Feedback(ctx, 4)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		if r.Kind == "inline" {
			got = append(got, r.Thread+":"+r.Resolved)
		}
	}
	if strings.Join(got, " ") != "23:true 24:false" {
		t.Errorf("threads: %v", got)
	}
}
