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
func (s splitFake) InlineDelete(ctx context.Context, id int64) error {
	*s.log = append(*s.log, fmt.Sprintf("inline-delete %d", id))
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
	want := "thread-edit 70,inline-edit 70 New.,thread-delete 70,inline-delete 70"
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
	if code, _, _ := run(t, c, nil, true, "comment", "delete", "70", "--inline"); code != ExitOK {
		t.Fatalf("code=%d", code)
	}
	if strings.Join(log, ",") != "inline-edit 70 New.,inline-delete 70" {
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
