package cli

import (
	"context"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// waitForge gives each pull request its own state.
type waitForge struct {
	depForge
	states map[int]forge.PRStatus
	said   map[int][]forge.FeedbackRow
	rules  []forge.Protection
	hidden bool // the token cannot read the branch rules
}

func (f waitForge) ProtectionList(context.Context) ([]forge.Protection, error) {
	if f.hidden {
		return nil, forge.ErrNotFound
	}
	return f.rules, nil
}

func (f waitForge) CurrentUser(context.Context) (string, error) { return "ada", f.err }

func (f waitForge) FeedbackPRs(context.Context, string, bool) ([]int, error) { return nil, f.err }

func (f waitForge) Feedback(_ context.Context, n int) ([]forge.FeedbackRow, error) {
	return append([]forge.FeedbackRow{}, f.said[n]...), f.err
}

func (f waitForge) PRStatus(_ context.Context, n int) (forge.PRStatus, error) {
	return f.states[n], f.err
}

func TestPRWaiting(t *testing.T) {
	c := waitForge{
		depForge: depForge{prs: []forge.PRInfo{
			{Number: 1, Title: "base", Head: "a", Base: "main", Author: "ada", Reviewers: []string{"bo", "cy"}},
			{Number: 2, Title: "top", Head: "b", Base: "a"},
			{Number: 3, Title: "draft", Head: "c", Base: "main", Author: "ada"},
			{Number: 4, Title: "ready", Head: "d", Base: "main", Author: "ada"},
		}},
		states: map[int]forge.PRStatus{
			1: {Mergeable: true, CI: "pending"},
			2: {CI: "failure"},
			3: {Draft: true, CI: "success"},
			4: {Mergeable: true, CI: "success"},
		},
	}
	code, out, errs := run(t, c, nil, true, "pr", "waiting")
	want := "1\trunning-check\tCI\tbase\n1\treview\tbo\tbase\n1\treview\tcy\tbase\n" +
		"2\tconflict\tauthor\ttop\n2\tred-check\tauthor\ttop\n2\tpull-request\t#1\ttop\n" +
		"3\tdraft\tada\tdraft\n4\tnothing\t-\tready\n"
	if code != ExitOK || out != want || errs != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if _, out, _ := run(t, c, nil, true, "pr", "waiting", "3", "--json"); out != `{"number":3,"on":"draft","who":"ada","title":"draft"}`+"\n" {
		t.Errorf("json of 3: %q", out)
	}
	if code, _, errs := run(t, c, nil, true, "pr", "waiting", "9"); code != ExitFail || !strings.Contains(errs, "number 9") {
		t.Errorf("missing: %d %q", code, errs)
	}
	if code, _, _ := run(t, c, nil, true, "pr", "waiting", "1", "2"); code != ExitUsage {
		t.Errorf("usage: %d", code)
	}
}

func saidRow(kind, user, state, at, body string) forge.FeedbackRow {
	return forge.FeedbackRow{Kind: kind, User: user, State: state, Created: "2027-01-01T" + at + ":00Z", Body: body, Resolved: "-"}
}

func TestPRWaitingOnReviewsRulesAndComments(t *testing.T) {
	c := waitForge{
		depForge: depForge{prs: []forge.PRInfo{
			{Number: 1, Title: "one", Head: "a", Base: "main", Author: "ada"},
			{Number: 2, Title: "two", Head: "b", Base: "release/2", Author: "ada"},
		}},
		states: map[int]forge.PRStatus{1: {Mergeable: true, CI: "success"}, 2: {Mergeable: true, CI: "success"}},
		said: map[int][]forge.FeedbackRow{
			// bo asks for changes. cy did too, and then approved. The question of cy comes last.
			1: {
				saidRow("comment", "cy", "-", "12:00", "Is this right, @dee?"),
				saidRow("review", "bo", "changes_requested", "10:00", "No."),
				saidRow("review", "cy", "changes_requested", "09:00", ""),
				saidRow("review", "cy", "approved", "11:00", ""),
			},
			// ada wrote after the comment, so it has a reply.
			2: {saidRow("comment", "bo", "-", "09:00", "Why?"), saidRow("comment", "ada", "-", "10:00", "Because.")},
		},
		rules: []forge.Protection{{Rule: "main", Approvals: 2}, {Rule: "release/*", Approvals: 1}},
	}
	want := "1\tchanges\tada, asked by bo\tone\n1\tapproval\t1 more\tone\n1\tcomment\tdee, asked by cy\tone\n" +
		"2\tapproval\t1 more\ttwo\n"
	if code, out, errs := run(t, c, nil, true, "pr", "waiting"); code != ExitOK || out != want {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	c.hidden, c.said = true, nil
	if _, out, _ := run(t, c, nil, true, "pr", "waiting", "2"); out != "2\tapproval-unknown\t-\ttwo\n" {
		t.Errorf("hidden rules: %q", out)
	}
}
