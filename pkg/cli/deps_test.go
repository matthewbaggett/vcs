package cli

import (
	"context"
	"reflect"
	"slices"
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
	rows := depRows([]forge.PRInfo{{Number: 1}, {Number: 2}}, map[int]depFacts{1: {body: "Depends on #2"}, 2: {body: "Depends on #1"}})
	if len(rows) != 2 {
		t.Fatalf("%+v", rows)
	}
	if got := depChain(rows, 1); len(got) != 2 {
		t.Errorf("%+v", got)
	}
}

// The guesses never turn a certain order round, and only a free pair gets one.
func TestPRDepsGuesses(t *testing.T) {
	prs := []forge.PRInfo{
		{Number: 1, Head: "a", Base: "main", HeadSHA: "s1"},
		{Number: 2, Head: "b", Base: "main", HeadSHA: "s2"},
		{Number: 3, Head: "c", Base: "main", HeadSHA: "s3"},
		{Number: 4, Head: "d", Base: "main", HeadSHA: "s4"},
	}
	rows := depRows(prs, map[int]depFacts{
		// 1 says that it waits for 3, and both change x.
		1: {files: []string{"x"}, recorded: []int{3}, commits: []string{"s1"}},
		2: {files: []string{"y"}, commits: []string{"s4", "s2"}},
		3: {files: []string{"x"}, commits: []string{"s3"}},
		4: {files: []string{"y", "x"}, commits: []string{"s4"}},
	})
	got := map[int][]depLink{}
	var order []int
	for _, r := range rows {
		got[r.Number] = r.Links
		order = append(order, r.Number)
	}
	want := map[int][]depLink{
		1: {{On: 3, Kind: "recorded"}},
		2: {{On: 4, Kind: "commits", Guess: true}},
		3: {},
		4: {{On: 1, Kind: "files", Guess: true}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("links %+v", got)
	}
	if !slices.Equal(order, []int{3, 1, 4, 2}) {
		t.Errorf("order %v", order)
	}
}
