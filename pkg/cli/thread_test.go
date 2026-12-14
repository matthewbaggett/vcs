package cli

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/lint"
)

// splitFake is a driver that keeps inline comments apart, replies in threads, and resolves them.
type splitFake struct {
	commenter
	threadMissing bool // the thread route says not found
	inlineMissing bool // the inline route says not found
	log           *[]string
}

func (s splitFake) CommentEdit(ctx context.Context, id int64, body string) error {
	*s.log = append(*s.log, fmt.Sprintf("thread-edit %d", id))
	if s.threadMissing {
		return forge.ErrNotFound
	}
	return nil
}
func (s splitFake) CommentDelete(ctx context.Context, id int64) error {
	*s.log = append(*s.log, fmt.Sprintf("thread-delete %d", id))
	if s.threadMissing {
		return forge.ErrNotFound
	}
	return nil
}
func (s splitFake) InlineEdit(ctx context.Context, id int64, body string) error {
	*s.log = append(*s.log, fmt.Sprintf("inline-edit %d %s", id, unstamp(body)))
	if s.inlineMissing {
		return forge.ErrNotFound
	}
	return nil
}
func (s splitFake) InlineDelete(ctx context.Context, pr int, id int64) error {
	*s.log = append(*s.log, fmt.Sprintf("inline-delete %d pr=%d", id, pr))
	if s.inlineMissing {
		return forge.ErrNotFound
	}
	return nil
}
func (s splitFake) ReplyInline(ctx context.Context, id int64, body string) (int64, string, error) {
	*s.log = append(*s.log, fmt.Sprintf("reply %d %s", id, unstamp(body)))
	return 71, "https://x/r/71", nil
}
func (s splitFake) ThreadResolve(ctx context.Context, thread string, resolved bool) error {
	*s.log = append(*s.log, fmt.Sprintf("thread %s %v", thread, resolved))
	return nil
}

func TestCommentReply(t *testing.T) {
	var log []string
	c := splitFake{log: &log}
	code, out, _ := run(t, c, nil, true, "comment", "reply", "70", "--body", "Fixed.")
	if code != ExitOK || out != "71\thttps://x/r/71\n" || log[0] != "reply 70 Fixed." {
		t.Fatalf("code=%d out=%q log=%v", code, out, log)
	}
}

func TestCommentReplyUsage(t *testing.T) {
	var log []string
	for _, args := range [][]string{
		{"comment", "reply"},
		{"comment", "reply", "x", "--body", "a"},
		{"comment", "reply", "70"},
		{"comment", "reply", "70", "--body", "a", "--body-file", "b"},
	} {
		if code, _, _ := run(t, splitFake{log: &log}, nil, true, args...); code != ExitUsage {
			t.Errorf("%v: code=%d, want usage", args, code)
		}
	}
	if len(log) != 0 {
		t.Errorf("a bad call sent %v", log)
	}
}

func TestCommentReplyLintStopsTheSend(t *testing.T) {
	var log []string
	var out, errb bytes.Buffer
	env := Env{
		Stdout: &out, Stderr: &errb,
		Getenv:    func(string) string { return "" },
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return splitFake{log: &log}, nil },
		Checkers:  []lint.Checker{stubChecker{fs: []lint.Finding{{Checker: "stub", Line: 1, Column: 1, Rule: "r", Message: "bad word"}}}},
	}
	code := Run(context.Background(), []string{"comment", "reply", "70", "--body", "x"}, env)
	if code != ExitLint || len(log) != 0 || !strings.Contains(errb.String(), "bad word") {
		t.Fatalf("code=%d log=%v err=%q", code, log, errb.String())
	}
}

func TestCommentReplyNoSupport(t *testing.T) {
	code, _, errOut := run(t, fake{}, nil, true, "comment", "reply", "70", "--body", "x")
	if code != ExitUnavailable || !strings.Contains(errOut, "can't reply inside a review thread") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestInlineEditAndDeleteFallBack(t *testing.T) {
	var log []string
	c := splitFake{log: &log, threadMissing: true}
	if code, out, _ := run(t, c, nil, true, "comment", "edit", "70", "--body", "New."); code != ExitOK || out != "ok\n" {
		t.Fatalf("edit: code=%d out=%q", code, out)
	}
	if code, _, _ := run(t, c, nil, true, "comment", "delete", "70"); code != ExitOK {
		t.Fatalf("delete: code=%d", code)
	}
	want := "thread-edit 70,inline-edit 70 New.,thread-delete 70,inline-delete 70 pr=0"
	if strings.Join(log, ",") != want {
		t.Errorf("log %v, want %s", log, want)
	}
}

func TestInlineFlagSkipsTheThreadRoute(t *testing.T) {
	var log []string
	c := splitFake{log: &log}
	if code, _, _ := run(t, c, nil, true, "comment", "edit", "70", "--inline", "--body", "New."); code != ExitOK {
		t.Fatalf("code=%d", code)
	}
	if code, _, _ := run(t, c, nil, true, "comment", "delete", "70", "--inline", "--pr", "14"); code != ExitOK {
		t.Fatalf("code=%d", code)
	}
	if strings.Join(log, ",") != "inline-edit 70 New.,inline-delete 70 pr=14" {
		t.Errorf("log %v", log)
	}
}

func TestEditNamesBothRoutesWhenNeitherFinds(t *testing.T) {
	var log []string
	c := splitFake{log: &log, threadMissing: true, inlineMissing: true}
	code, _, errOut := run(t, c, nil, true, "comment", "edit", "70", "--body", "x")
	if code != ExitFail || !strings.Contains(errOut, "as a thread comment or as an inline comment") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestThreadVerbs(t *testing.T) {
	var log []string
	c := splitFake{log: &log}
	if code, out, _ := run(t, c, nil, true, "thread", "resolve", "PRRT_1"); code != ExitOK || out != "ok\n" {
		t.Fatalf("resolve: code=%d out=%q", code, out)
	}
	if code, _, _ := run(t, c, nil, true, "thread", "unresolve", "PRRT_1"); code != ExitOK {
		t.Fatalf("unresolve: code=%d", code)
	}
	if strings.Join(log, ",") != "thread PRRT_1 true,thread PRRT_1 false" {
		t.Errorf("log %v", log)
	}
	if code, _, _ := run(t, c, nil, true, "thread", "resolve"); code != ExitUsage {
		t.Errorf("no id: code=%d", code)
	}
}

func TestThreadNoSupport(t *testing.T) {
	code, _, errOut := run(t, fake{}, nil, true, "thread", "resolve", "PRRT_1")
	if code != ExitUnavailable || !strings.Contains(errOut, "can't resolve a review thread") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

// reviewer is a fake driver that posts reviews.
type reviewer struct {
	fake
	got *forge.NewReview
	pr  *int
}

func (r reviewer) PRReview(_ context.Context, n int, in forge.NewReview) (int64, string, error) {
	*r.got, *r.pr = in, n
	return 9, "https://x/pulls/14#review-9", nil
}

func TestPRReview(t *testing.T) {
	var got forge.NewReview
	var pr int
	c := reviewer{got: &got, pr: &pr}
	code, out, _ := run(t, c, nil, true, "pr", "review", "14", "--body", "Two notes.", "--path", "a.go", "--line", "4", "--inline-body", "Rename.")
	if code != ExitOK || out != "9\thttps://x/pulls/14#review-9\n" || pr != 14 {
		t.Fatalf("code=%d out=%q pr=%d", code, out, pr)
	}
	if got.Event != "comment" || unstamp(got.Body) != "Two notes." || got.Path != "a.go" || got.Line != 4 || got.InlineBody != "Rename." {
		t.Errorf("review %+v", got)
	}
	if code, _, _ := run(t, c, nil, true, "pr", "review", "14", "--body", "Looks good.", "--event", "approve"); code != ExitOK || got.Event != "approve" || got.Path != "" {
		t.Errorf("approve: code=%d review=%+v", code, got)
	}
}

func TestPRReviewUsage(t *testing.T) {
	var got forge.NewReview
	var pr int
	c := reviewer{got: &got, pr: &pr}
	for _, args := range [][]string{
		{"pr", "review"},
		{"pr", "review", "x", "--body", "a"},
		{"pr", "review", "14"},
		{"pr", "review", "14", "--body", "a", "--body-file", "b"},
		{"pr", "review", "14", "--body", "a", "--event", "merge"},
		{"pr", "review", "14", "--body", "a", "--path", "a.go"},
		{"pr", "review", "14", "--body", "a", "--path", "a.go", "--line", "x", "--inline-body", "b"},
		{"pr", "review", "14", "--body", "a", "--path", "a.go", "--line", "0", "--inline-body", "b"},
	} {
		if code, _, _ := run(t, c, nil, true, args...); code != ExitUsage {
			t.Errorf("%v: code=%d, want usage", args, code)
		}
	}
	if pr != 0 {
		t.Errorf("a bad call sent a review")
	}
}

func TestPRReviewLintsBothTexts(t *testing.T) {
	for _, flags := range [][]string{
		{"--body", "ok", "--path", "a.go", "--line", "1", "--inline-body", "bad"},
		{"--body", "bad"},
	} {
		var got forge.NewReview
		var pr int
		c := reviewer{got: &got, pr: &pr}
		var out, errb bytes.Buffer
		env := Env{
			Stdout: &out, Stderr: &errb,
			Getenv:    func(string) string { return "" },
			RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
			NewClient: func(string, string) (forge.Client, error) { return c, nil },
			Checkers:  []lint.Checker{textChecker{bad: "bad"}},
		}
		code := Run(context.Background(), append([]string{"pr", "review", "14"}, flags...), env)
		if code != ExitLint || pr != 0 {
			t.Errorf("%v: code=%d pr=%d err=%q", flags, code, pr, errb.String())
		}
	}
}

func TestPRReviewNoSupport(t *testing.T) {
	code, _, errOut := run(t, fake{}, nil, true, "pr", "review", "14", "--body", "x")
	if code != ExitUnavailable || !strings.Contains(errOut, "no review support") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

// textChecker flags any text that holds the word in bad.
type textChecker struct{ bad string }

func (textChecker) Name() string { return "text" }
func (t textChecker) Check(s string) ([]lint.Finding, error) {
	if strings.Contains(s, t.bad) {
		return []lint.Finding{{Checker: "text", Line: 1, Column: 1, Rule: "r", Message: "bad word"}}, nil
	}
	return nil, nil
}
