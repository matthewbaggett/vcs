package cli

import (
	"bytes"
	"context"
	"strings"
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

func (f listForge) LabelList(context.Context) ([]forge.Label, error) {
	return []forge.Label{{ID: 1, Name: "bug", Color: "ff0000"}}, f.err
}

func (f listForge) LabelCreate(context.Context, string, string, string) error { return f.err }

func (f listForge) LabelRename(context.Context, int64, string) error { return f.err }

func (f listForge) RunnerList(context.Context) ([]forge.Runner, error) {
	return []forge.Runner{{ID: 2, Name: "r", Status: "online"}}, f.err
}

func (f listForge) ProtectionList(context.Context) ([]forge.Protection, error) {
	return []forge.Protection{{Rule: "main", Approvals: 1, Push: "none", Admins: true}}, f.err
}

func TestMoreListsAsJSON(t *testing.T) {
	c := listForge{}
	for want, noun := range map[string]string{
		`{"id":1,"name":"bug","color":"ff0000","description":""}`:                  "label",
		`{"id":2,"name":"r","status":"online","labels":[],"uuid":"","version":""}`: "runners",
		`{"rule":"main","contexts":[],"approvals":1,"push":"none","admins":true}`:  "protection",
	} {
		code, out, errs := run(t, c, nil, true, noun, "list", "--json")
		if code != ExitOK || !firstLine(out, want) {
			t.Errorf("%s: code=%d out=%q err=%q", noun, code, out, errs)
		}
	}
}

// --agent asks for JSON. A signal of the environment keeps the text, and so does --human.
func TestAgentFlagTurnsOnJSON(t *testing.T) {
	c := listForge{fake{pr: forge.PRStatus{State: "open"}}}
	for _, args := range [][]string{{"board", "list", "--agent"}, {"board", "list", "--json"}} {
		code, out, errs := run(t, c, nil, true, args...)
		if code != ExitOK || !firstLine(out, `{"id":"1","title":"Plan","url":"https://git.example/o/r/projects/1"}`) {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
	}
	for _, args := range [][]string{{"board", "list"}, {"board", "list", "--human"}} {
		if _, out, _ := run(t, c, map[string]string{"CLAUDECODE": "1"}, false, args...); out != "1\tPlan\thttps://git.example/o/r/projects/1\n" {
			t.Errorf("%v: %q", args, out)
		}
	}
	if _, out, errs := run(t, c, nil, true, "label", "list", "--agent"); !firstLine(out, `{"id":1,"name":"bug","color":"ff0000","description":""}`) || !strings.Contains(errs, "vcs: next:") {
		t.Errorf("a verb with its own --json: %q %q", out, errs)
	}
}

func TestRowFields(t *testing.T) {
	got := rowFields([]string{"#n", "#size", "name", "extra"}, []string{"7", "-", "x"})
	if len(got) != 3 || got[0].value != int64(7) || got[1].value != "-" || got[2].name != "name" {
		t.Errorf("%+v", got)
	}
}

// A view is one object, and a text inside it loses its control characters too.
func TestViewsAsJSON(t *testing.T) {
	var out bytes.Buffer
	env := Env{Stdout: &out}
	issueJSON(env, forge.IssueInfo{Number: 3, Title: "t", State: "open", ID: 8, Body: "a\nb", Comments: []forge.Comment{{Author: "bo", Body: "x\x1b[31my"}}})
	releaseViewJSON(env, forge.Release{Tag: "v1", Published: "p", Created: "c", Assets: []forge.ReleaseAsset{{Name: "f", Size: 2, URL: "u"}}})
	want := `{"number":3,"title":"t","state":"open","labels":[],"milestone":"","id":8,"url":"","body":"a\nb","comments":[{"author":"bo","created":"","body":"xy"}]}` + "\n" +
		`{"tag":"v1","state":"published","title":"","date":"p","url":"","body":"","files":[{"name":"f","size":2,"url":"u"}]}` + "\n"
	if out.String() != want {
		t.Errorf("%q", out.String())
	}
}
