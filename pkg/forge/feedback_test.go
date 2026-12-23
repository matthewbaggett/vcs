package forge

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// feedbackGetter answers each path with a fixed body. A path matches by its prefix, so the page
// parameters do not matter.
func feedbackGetter(t *testing.T, routes map[string]string) Getter {
	t.Helper()
	return func(_ context.Context, path string) ([]byte, error) {
		for prefix, body := range routes {
			if strings.HasPrefix(path, prefix) {
				return []byte(body), nil
			}
		}
		return nil, fmt.Errorf("no route for %s", path)
	}
}

const forgejoComments = `[
 {"id": 7, "user": {"login": "maria"}, "created_at": "2026-11-24T10:00:00Z", "body": "Looks fine.\nOne nit."},
 {"id": 8, "user": {}, "created_at": "", "body": "x"}
]`

const forgejoReviews = `[
 {"id": 7, "user": {"login": "ben"}, "state": "APPROVED", "body": "", "submitted_at": "2026-11-24T11:00:00Z", "comments_count": 0},
 {"id": 9, "user": {"login": "ben"}, "state": "REQUEST_CHANGES", "body": "Fix it.", "submitted_at": "2026-11-24T12:00:00Z", "comments_count": 2},
 {"id": 10, "user": {"login": "ben"}, "state": "COMMENT", "body": "A note.", "created_at": "2026-11-24T13:00:00Z", "comments_count": 0},
 {"id": 11, "user": {"login": "ben"}, "state": "COMMENT", "body": "", "created_at": "2026-11-24T14:00:00Z", "comments_count": 0},
 {"id": 12, "user": {"login": "ben"}, "state": "PENDING", "body": "Draft.", "created_at": "2026-11-24T15:00:00Z", "comments_count": 0}
]`

func TestFeedbackOfForgejo(t *testing.T) {
	get := feedbackGetter(t, map[string]string{
		"repos/o/r/issues/5/comments":          forgejoComments,
		"repos/o/r/pulls/5/reviews/9/comments": `[{"id": 70, "user": {"login": "ben"}, "created_at": "2026-11-24T12:01:00Z", "path": "a.go", "position": 4, "line": 9, "body": "Rename."}, {"id": 71, "user": {"login": "ben"}, "created_at": "2026-11-24T12:02:00Z", "path": "b.go", "line": 3, "body": "Why?"}]`,
		"repos/o/r/pulls/5/reviews?":           forgejoReviews,
	})
	got, err := FeedbackOf(context.Background(), get, "o/r", 5, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []FeedbackRow{
		{5, "comment", 7, "maria", "2026-11-24T10:00:00Z", "-", "-", "Looks fine.\nOne nit.", "-", "-", ""},
		{5, "comment", 8, "-", "-", "-", "-", "x", "-", "-", ""},
		{5, "review", 7, "ben", "2026-11-24T11:00:00Z", "approved", "-", "", "-", "-", ""},
		{5, "review", 9, "ben", "2026-11-24T12:00:00Z", "changes_requested", "-", "Fix it.", "-", "-", ""},
		{5, "review", 10, "ben", "2026-11-24T13:00:00Z", "commented", "-", "A note.", "-", "-", ""},
		{5, "inline", 70, "ben", "2026-11-24T12:01:00Z", "-", "a.go:4", "Rename.", "-", "-", ""},
		{5, "inline", 71, "ben", "2026-11-24T12:02:00Z", "-", "b.go:3", "Why?", "-", "-", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows differ\n got  %+v\n want %+v", got, want)
	}
}

func TestFeedbackOfGitHub(t *testing.T) {
	get := feedbackGetter(t, map[string]string{
		"repos/o/r/issues/5/comments": `[{"id": 1, "user": {"login": "maria"}, "created_at": "2026-11-24T10:00:00Z", "body": "Hi"}]`,
		"repos/o/r/pulls/5/reviews":   `[{"id": 2, "user": {"login": "ben"}, "state": "CHANGES_REQUESTED", "body": "", "submitted_at": "2026-11-24T11:00:00Z"}]`,
		"repos/o/r/pulls/5/comments":  `[{"id": 3, "user": {"login": "ben"}, "created_at": "2026-11-24T11:01:00Z", "path": "a.go", "line": null, "original_line": 12, "body": "Here."}, {"id": 4, "user": {"login": "ben"}, "created_at": "2026-11-24T11:02:00Z", "path": "b.go", "line": 7, "original_line": 9, "body": "There."}]`,
	})
	got, err := FeedbackOf(context.Background(), get, "o/r", 5, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []FeedbackRow{
		{5, "comment", 1, "maria", "2026-11-24T10:00:00Z", "-", "-", "Hi", "-", "-", ""},
		{5, "review", 2, "ben", "2026-11-24T11:00:00Z", "changes_requested", "-", "", "-", "-", ""},
		{5, "inline", 3, "ben", "2026-11-24T11:01:00Z", "-", "a.go:12", "Here.", "-", "-", ""},
		{5, "inline", 4, "ben", "2026-11-24T11:02:00Z", "-", "b.go:7", "There.", "-", "-", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows differ\n got  %+v\n want %+v", got, want)
	}
}

func TestOpenPRsForKeepsTheWriterTheAssigneeAndTheReviewer(t *testing.T) {
	get := feedbackGetter(t, map[string]string{"repos/o/r/pulls?state=open": `[
 {"number": 1, "user": {"login": "me"}},
 {"number": 2, "user": {"login": "x"}, "assignees": [{"login": "me"}]},
 {"number": 3, "user": {"login": "x"}, "requested_reviewers": [{"login": "me"}]},
 {"number": 4, "user": {"login": "x"}}
]`})
	got, err := OpenPRsFor(context.Background(), get, "o/r", "me", false, "limit")
	if err != nil || !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Errorf("got %v, %v, want [1 2 3]", got, err)
	}
	all, _ := OpenPRsFor(context.Background(), get, "o/r", "me", true, "limit")
	if !reflect.DeepEqual(all, []int{1, 2, 3, 4}) {
		t.Errorf("all-authors got %v", all)
	}
}

func TestFeedbackReadsEveryPage(t *testing.T) {
	var page1 []string
	for i := 1; i <= 50; i++ {
		page1 = append(page1, fmt.Sprintf(`{"id": %d, "user": {"login": "u"}, "body": "b"}`, i))
	}
	calls := 0
	get := func(_ context.Context, path string) ([]byte, error) {
		calls++
		switch {
		case strings.Contains(path, "issues/5/comments") && strings.HasSuffix(path, "page=1"):
			return []byte("[" + strings.Join(page1, ",") + "]"), nil
		case strings.Contains(path, "issues/5/comments"):
			return []byte(`[{"id": 51, "user": {"login": "u"}, "body": "b"}]`), nil
		}
		return []byte(`[]`), nil
	}
	got, err := FeedbackOf(context.Background(), get, "o/r", 5, false)
	if err != nil || len(got) != 51 {
		t.Fatalf("got %d rows, %v, want 51", len(got), err)
	}
}

func TestFeedbackFailsOnAnError(t *testing.T) {
	get := func(context.Context, string) ([]byte, error) { return nil, fmt.Errorf("down") }
	if _, err := FeedbackOf(context.Background(), get, "o/r", 5, false); err == nil {
		t.Error("an error of the server must stop the read")
	}
	notList := func(context.Context, string) ([]byte, error) { return []byte(`{"message":"x"}`), nil }
	if _, err := FeedbackOf(context.Background(), notList, "o/r", 5, false); err == nil {
		t.Error("a body that is not a list must stop the read")
	}
}

func TestLoginOf(t *testing.T) {
	get := feedbackGetter(t, map[string]string{"user": `{"login": "maria"}`})
	if got, err := LoginOf(context.Background(), get); err != nil || got != "maria" {
		t.Errorf("got %q, %v", got, err)
	}
}
