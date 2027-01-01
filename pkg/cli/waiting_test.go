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
