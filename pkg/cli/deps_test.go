package cli

import (
	"context"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// depForge is a forge with four open pull requests and their bodies.
type depForge struct {
	fake
	prs    []forge.PRInfo
	bodies map[int]string
}

func (f depForge) PRList(context.Context, forge.ListFilter) ([]forge.PRInfo, error) {
	return append([]forge.PRInfo{}, f.prs...), f.err
}

func (f depForge) IssueList(context.Context, forge.ListFilter) ([]forge.IssueInfo, error) {
	return nil, f.err
}

func (f depForge) IssueView(_ context.Context, n int) (forge.IssueInfo, error) {
	return forge.IssueInfo{Number: n, Body: f.bodies[n]}, nil
}

func TestPRDeps(t *testing.T) {
	c := depForge{
		prs: []forge.PRInfo{
			{Number: 4, Title: "alone", Head: "d", Base: "main"},
			{Number: 1, Title: "top", Head: "a", Base: "b"},
			{Number: 2, Title: "base", Head: "b", Base: "main"},
			{Number: 3, Title: "last", Head: "c", Base: "main"},
			// A fork with main as its head is no base of each other one.
			{Number: 5, Title: "fork", Head: "main", Base: "main"},
		},
		bodies: map[int]string{
			3: "Text.\r\nDepends on #1\r\n- depends on: #2\nDepends on #99\nDepends on #3\n",
			4: "This depends on #2 in a sentence, which is no declaration.",
		},
	}
	code, out, errs := run(t, c, nil, true, "pr", "deps")
	want := "2\t\t\tbase\n1\t2\tstacked\ttop\n3\t1,2\tdeclared\tlast\n4\t\t\talone\n5\t\t\tfork\n"
	if code != ExitOK || out != want || errs != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	// The chain of one holds what it waits for and what waits for it.
	if _, out, _ := run(t, c, nil, true, "pr", "deps", "1"); out != "2\t\t\tbase\n1\t2\tstacked\ttop\n3\t1,2\tdeclared\tlast\n" {
		t.Errorf("chain of 1: %q", out)
	}
	if _, out, _ := run(t, c, nil, true, "pr", "deps", "4"); out != "4\t\t\talone\n" {
		t.Errorf("chain of 4: %q", out)
	}
	_, out, _ = run(t, c, nil, true, "pr", "deps", "1", "--json")
	if !strings.Contains(out, `{"number":1,"after":[2],"links":[{"on":2,"kind":"stacked"}],"title":"top"}`) {
		t.Errorf("json: %q", out)
	}
	if code, _, errs := run(t, c, nil, true, "pr", "deps", "9"); code != ExitFail || !strings.Contains(errs, "number 9") {
		t.Errorf("missing: %d %q", code, errs)
	}
	if code, _, _ := run(t, c, nil, true, "pr", "deps", "x"); code != ExitUsage {
		t.Errorf("usage: %d", code)
	}
}

// A ring of declarations must end, and each pull request prints one time.
func TestPRDepsRing(t *testing.T) {
	rows := depRows([]forge.PRInfo{{Number: 1}, {Number: 2}}, map[int]string{1: "Depends on #2", 2: "Depends on #1"})
	if len(rows) != 2 {
		t.Fatalf("%+v", rows)
	}
	if got := depChain(rows, 1); len(got) != 2 {
		t.Errorf("%+v", got)
	}
}
