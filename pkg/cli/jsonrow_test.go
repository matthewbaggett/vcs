package cli

import (
	"context"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

type listForge struct{ fake }

func (f listForge) PRList(context.Context, forge.ListFilter) ([]forge.PRInfo, error) {
	return []forge.PRInfo{{Number: 7, Title: "a\x1b[31m \"title\"", Head: "h", Base: "main", Mergeable: true}}, f.err
}

func (f listForge) IssueList(context.Context, forge.ListFilter) ([]forge.IssueInfo, error) {
	return []forge.IssueInfo{{Number: 3, Title: "t", State: "open", Labels: []string{"bug"}, Milestone: "m"}}, f.err
}

func (f listForge) IssueView(context.Context, int) (forge.IssueInfo, error) {
	return forge.IssueInfo{}, f.err
}

func TestListsAsJSON(t *testing.T) {
	c := listForge{fake{
		runs: []forge.Run{{ID: 5, Index: 2, Status: "success", Ref: "main", SHA: "abc", Title: "t", URL: "u"}},
		jobs: []forge.Job{{ID: 9, Name: "test", Status: "failure", Attempt: 1, NoLog: true}},
	}}
	for want, args := range map[string][]string{
		`{"number":7,"title":"a \"title\"","head":"h","base":"main","mergeable":true,"ci":"","labels":[],"milestone":""}`: {"pr", "list"},
		`{"number":3,"title":"t","state":"open","labels":["bug"],"milestone":"m"}`:                                        {"issue", "list"},
		`{"id":5,"index":2,"status":"success","branch":"main","sha":"abc","title":"t","url":"u"}`:                         {"ci", "runs"},
		`{"kind":"job","id":9,"name":"test","status":"failure","attempt":1,"note":"no-log"}`:                              {"ci", "jobs", "5"},
	} {
		code, out, errs := run(t, c, nil, true, append(args, "--json")...)
		if code != ExitOK || !firstLine(out, want) {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
	}
}

func firstLine(out, want string) bool {
	return len(out) > len(want) && out[:len(want)+1] == want+"\n"
}
