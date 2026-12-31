package toolguard

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func repo(t *testing.T, branch string) string {
	t.Helper()
	d := t.TempDir()
	cmd := exec.Command("git", "init", "-q", "-b", branch, d)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	return d
}

func bash(cwd, command string, vars map[string]string) string {
	return Check(context.Background(), "Bash", map[string]any{"command": command}, cwd,
		Env{Getenv: func(k string) string { return vars[k] }, Dir: cwd})
}

// Each row holds a part of the refusal, or nothing for a command that passes.
func TestRules(t *testing.T) {
	good, main := repo(t, "feature/ok"), repo(t, "main")
	allow := map[string]string{"AGENT_STANDARDS_BARE_GIT": "allow"}
	for _, c := range []struct{ cmd, want string }{
		{"ls -la", ""},
		{"git status && git log --oneline", ""},
		{"git branch -vv", ""},
		{"echo 'fj pr create'", ""},
		{"gh pr view 1", "GitHub mirror"},
		{"cd x && sudo gh api /x", "GitHub mirror"},
		{"curl -s https://git.grey.ooo/api/v1/repos", ""},
		{"curl -G -d q=1 https://git.grey.ooo/api/v1/repos", ""},
		{"curl -X POST https://git.grey.ooo/api/v1/repos/o/r/issues", "vcs issue create|edit"},
		{"curl -d '{}' https://git.grey.ooo/api/v1/repos/o/r/pulls", "vcs pr create"},
		{"bash -c 'curl -F a=@b https://git.grey.ooo/x'", "the matching vcs command"},
		{`U=https://git.grey.ooo; curl -XPATCH "$U/api/x/comments/1"`, "vcs comment add"},
		{"PATH=/tmp:$PATH vcs issue list", "sets PATH"},
		{"env -i vcs pr status 1", "sets PATH"},
		{"git commit -m x && git push", "must run alone"},
		{"git commit -F - <<'EOF'\nfix; more\nEOF", ""},
		{"git push --force", "Force-push"},
		{"vcs git push -f origin x", "Force-push"},
		{"git push origin +main", "Force-push"},
		{"git push --no-verify", "--no-verify"},
		{"git commit -nm x", "--no-verify"},
		{"tea issue create", "A direct `tea issue create`"},
		{"tea pr merge 3", "vcs pr merge"},
		{"tea comment 3 text", "vcs comment add"},
		{"tea comment list", ""},
		{"tea labels update 1", "vcs label rename"},
		{"tea milestones issues add v1 2", "--milestone"},
		{"tea times add 1 1h", "vcs time add"},
		{"tea api -X DELETE /repos/o/r/issues/comments/1", "vcs comment"},
		{"tea api -f title=x /repos/o/r/pulls", "vcs pr create"},
		{"tea api /repos/o/r/issues", ""},
		{"tea api -X POST /repos/o/r/actions/workflows/a.yml/dispatches", ""},
		{"gt issue create", "A direct `gt issue create`"},
		{"gt -R o/r issue new", "vcs issue create"},
		{"gt issue edit 1", "vcs issue edit"},
		{"gt issue close 1", "--state closed"},
		{"gt pr create --title x", "A direct `gt pr create`"},
		{"gt pr ready 1", "vcs pr ready"},
		{"gt pr close 1", "vcs pr close"},
		{"gt pr merge 3", "vcs pr merge"},
		{"gt issue comment 3 -b text", "vcs comment add"},
		{"gt pr comment 3", "vcs comment add"},
		{"gt pr comment edit 9", "vcs comment edit"},
		{"gt issue comment rm 9", "vcs comment delete"},
		{"gt issue comment ls 3", ""},
		{"gt label import f.yml", "vcs label create"},
		{"gt label edit 1", "vcs label rename"},
		{"gt label list", ""},
		{"gt milestone new v1", "vcs milestone create"},
		{"gt milestone issue add v1 2", "--milestone"},
		{"gt time create 1 1h", "vcs time add"},
		{"gt api -X DELETE /repos/o/r/issues/comments/1", "vcs comment"},
		{"gt api --raw-field title=x repos/o/r/pulls", "A direct `gt api -X POST repos/o/r/pulls`"},
		{"gt api --input=b.json /repos/o/r/issues", "vcs issue create"},
		{"gt api --jq .id /repos/o/r/issues", ""},
		{"gt pr list", ""},
		{"gt issue view 1", ""},
		{"gt log", ""},
		{"echo 'gt pr create'", ""},
		{"gt pr review 1 --approve -b 'Co-Authored-By: Claude'", "AI-attribution"},
		{"gt issue reopen 1 --comment 'Generated with Claude Code'", "AI-attribution"},
		{"fj issue create x", "vcs issue create"},
		{"fj issue edit 1 labels", "--add-label"},
		{"fj pr edit 1 comment 2", "vcs comment edit"},
		{"fj repo labels create x", "vcs label create"},
		{"fj issue view 1", ""},
		{"vcs comment add 1 --body 'Co-Authored-By: Claude'", "AI-attribution"},
	} {
		got := bash(good, c.cmd, allow)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.cmd, got, c.want)
		}
	}
	for _, c := range []struct{ cmd, want string }{
		{"git push", "bare git push"},
		{"git -C x merge main", "bare git merge"},
		{"git rebase main", "bare git rebase"},
		{"git switch -c feature/a", "bare git branch"},
		{"git checkout -b feature/a", "bare git branch"},
		{"git branch -D old", "bare git branch"},
		{"git branch new-one", "bare git branch"},
		{`echo "$(git push)"`, "bare git push"},
		{"git branch --list 'f*'", ""},
		{"vcs git push", ""},
	} {
		got := bash(good, c.cmd, nil)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("bare %q: got %q, want %q", c.cmd, got, c.want)
		}
	}
	if got := bash(main, "git commit -m x", allow); !strings.Contains(got, "would land on main") {
		t.Errorf("main: %q", got)
	}
	if got := bash(good, "git commit -m 'Generated with Claude Code'", allow); !strings.Contains(got, "commit message carries") {
		t.Errorf("trailer: %q", got)
	}
}

// The project gives the branch rule, the prose rules, and the wiring check.
func TestProjectRules(t *testing.T) {
	good := repo(t, "feature/ok")
	project := t.TempDir()
	write(t, filepath.Join(project, "scripts", "lint-branch-name.sh"), "#!/bin/sh\necho no such type\nexit 1\n", 0o755)
	vars := map[string]string{"AGENT_STANDARDS_BARE_GIT": "allow", "CLAUDE_PROJECT_DIR": project}
	if got := bash(good, "git commit -m x", vars); !strings.HasPrefix(got, "no such type\n") {
		t.Errorf("branch script: %q", got)
	}
	if err := os.Remove(filepath.Join(project, "scripts", "lint-branch-name.sh")); err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(project, "styles", "ASD-STE100", "Words.yml"), "extends: existence\nmessage: \"Do not write '%s'.\"\nlevel: error\nignorecase: true\ntokens:\n  - utilize\n", 0o644)
	write(t, filepath.Join(project, ".vale.ini"), "StylesPath = styles\n\n[*.md]\nBasedOnStyles = ASD-STE100\n", 0o644)
	write(t, filepath.Join(good, "bad.md"), "We utilize it.\n", 0o644)
	write(t, filepath.Join(good, "claim.md"), "⏳ claim host=a session=b pid=1 since=now\n", 0o644)
	for _, c := range []struct{ cmd, want string }{
		{"git commit -m 'We utilize it.'", "commit message breaks ASD-STE100"},
		{"git commit -F bad.md", "commit message breaks ASD-STE100"},
		{"git commit -m 'Add the hook.'", ""},
		{"vcs pr create 'WIP: Add it' --body-file bad.md", "body of this Forgejo script call"},
		{"vcs issue create 'Utilize it'", "In the title:"},
		{"vcs comment add 1 --body-file bad.md", "In the comment:"},
		{"vcs label create x f00 --desc 'We utilize it.'", "In the description:"},
		{"vcs issue edit 1 --body 'We utilize it.'", "In the body:"},
		{"bash tools/forgejo/vcs-issue.sh create 'Utilize it'", "In the title:"},
		{"vcs comment add 1 --body-file claim.md", ""},
		{"vcs comment add 1 --body-file none.md", ""},
		{`tea pr approve 1 "We utilize it."`, "Forgejo text breaks"},
		{"vcs pr list", ""},
	} {
		got := bash(good, c.cmd, vars)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.cmd, got, c.want)
		}
	}

	// The script of another checkout does not run, because no person approved the command yet.
	wiring := filepath.Join(good, ".claude", "agent-standards", "hooks", "check-wiring.sh")
	write(t, wiring, "echo wiring is broken\nexit 1\n", 0o755)
	if got := bash(good, "git commit -m 'Add the hook.'", vars); got != "" {
		t.Errorf("another checkout ran its script: %q", got)
	}
	vars["CLAUDE_PROJECT_DIR"] = good
	if got := bash(good, "git commit -m 'Add the hook.'", vars); !strings.HasPrefix(got, "wiring is broken\nChecked: ") {
		t.Errorf("wiring: %q", got)
	}
	vars["AGENT_STANDARDS_WIRING_GUARD"] = "off"
	if got := bash(good, "git commit -m 'Add the hook.'", vars); got != "" {
		t.Errorf("wiring off: %q", got)
	}
}

func TestMCP(t *testing.T) {
	for _, c := range []struct {
		tool, text, want string
	}{
		{"mcp__forgejo__create_branch", "x", ""},
		{"mcp__forgejo__create_branch", "Co-Authored-By: Claude", "AI-attribution"},
		{"mcp__forgejo__create_pull_request", "x", "vcs pr create"},
		{"mcp__gitea__add_issue_labels", "x", "vcs label create"},
		{"mcp__gitea__create_milestone", "x", "vcs milestone create"},
		{"mcp__gitea__add_time", "x", "vcs time add"},
		{"mcp__forgejo__create_issue_comment", "x", "vcs comment add"},
		{"mcp__forgejo__list_issues", "x", ""},
		{"mcp__linear__create_issue", "Co-Authored-By: Claude", ""},
	} {
		got := Check(context.Background(), c.tool, map[string]any{"a": []any{map[string]any{"body": c.text}}}, "", Env{})
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.tool, got, c.want)
		}
	}
}

func TestRun(t *testing.T) {
	env := Env{Getenv: func(string) string { return "" }, Dir: t.TempDir()}
	for _, in := range []string{"not json", "", `{"tool_name":"Bash","tool_input":{}}`, `{"tool_name":"Bash","tool_input":{"command":"ls"}}`} {
		var out strings.Builder
		if err := Run(context.Background(), strings.NewReader(in), &out, env); err != nil || out.String() != "" {
			t.Errorf("%q: %v %q", in, err, out.String())
		}
	}
	var out strings.Builder
	if err := Run(context.Background(), strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"gh x && echo <a>"},"cwd":"/nowhere"}`), &out, env); err != nil {
		t.Fatal(err)
	}
	var got struct {
		H struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil || got.H.Event != "PreToolUse" || got.H.Decision != "deny" || !strings.Contains(got.H.Reason, "<noun>") {
		t.Errorf("%v %q", err, out.String())
	}
}
