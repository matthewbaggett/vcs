package guard

import "testing"

func TestBranch(t *testing.T) {
	for _, ok := range []string{"feature/pr-watch", "fix/x", "ci/quality-gate-workflow", "chore/wire-vale", "fix/go-1.27", "build/github.com-x-3.x", "fix/a.locked"} {
		if r := Branch(ok); r != nil {
			t.Errorf("%s refused: %v", ok, r)
		}
	}
	for _, bad := range []string{"main", "feat/pr-watch", "fix/Upper", "fix/", "fix/a_b", "wip", "fix/.a", "fix/a.", "fix/a..b", "fix/a-.b", "fix/a.lock", "fix.x/a"} {
		if Branch(bad) == nil {
			t.Errorf("%s allowed", bad)
		}
	}
}

func TestShaped(t *testing.T) {
	for _, ok := range []string{"renovate/github.com-wailsapp-wails-v3-3.x", "comfyui/a-fix"} {
		if !Shaped(ok) {
			t.Errorf("%s refused", ok)
		}
	}
	for _, bad := range []string{"renovate/.x", "renovate/x.", "renovate/x..y", "renovate/x.lock", "renovate/major/x", "renovate.x/y"} {
		if Shaped(bad) {
			t.Errorf("%s allowed", bad)
		}
	}
}

func TestCommitOnMain(t *testing.T) {
	if Commit("main", "Add a thing") == nil {
		t.Error("main allowed")
	}
	if r := Commit("fix/x", "Add a thing"); r != nil {
		t.Errorf("refused: %v", r)
	}
}

func TestCredit(t *testing.T) {
	for _, bad := range []string{
		"Add x\n\nCo-Authored-By: Claude Sonnet <noreply@anthropic.com>",
		"Body\n\n🤖 Generated with [Claude Code](https://claude.com/claude-code)",
		"co-authored-by: Copilot <x@y>",
	} {
		if Credit(bad) == nil {
			t.Errorf("allowed %q", bad)
		}
	}
	if r := Credit("Add x\n\nCo-authored-by: Ada Lovelace <ada@example.com>"); r != nil {
		t.Errorf("refused a person: %v", r)
	}
}

func TestPush(t *testing.T) {
	for _, bad := range [][]string{{"--force"}, {"-f"}, {"--force-with-lease"}, {"origin", "+main"}, {"--no-verify"}} {
		if Push(bad) == nil {
			t.Errorf("allowed %v", bad)
		}
	}
	for _, bad := range [][]string{
		{"--delete", "origin", "x"}, {"--del", "origin", "x"}, {"-d", "origin", "x"}, {"-qd", "origin", "x"},
		{"--prune"}, {"--mirror"}, {"--mir"}, {"--all"}, {"--branches"}, {"--receive-pack=sh"}, {"--exec", "sh"},
		{"origin", ":x"}, {"origin", "HEAD:main"}, {"-u", "origin", "x:refs/heads/master"}, {"-o", "ci.skip", "origin", "HEAD:main"},
		{"origin", "feature/x:heads/main"}, {"origin", "x:heads/master"},
	} {
		if Push(bad) == nil {
			t.Errorf("allowed %v", bad)
		}
	}
	for _, good := range [][]string{
		{"-u", "origin", "fix/x"}, {"git@forge.example:o/r.git", "fix/x"}, {"--tags"}, {"origin", "v1.0.0"},
		{"-o", "a:b", "origin", "fix/x"}, {"origin", "HEAD:refs/heads/fix/y"}, {"-odelete", "origin"}, {"--push-option", "k:v", "origin", "fix/x"},
		{"--push-option=k:v"}, {"--dry-run", "--porcelain"}, {"--follow-tags", "--atomic"},
	} {
		if r := Push(good); r != nil {
			t.Errorf("refused %v: %v", good, r)
		}
	}
}

func TestSuggestBranch(t *testing.T) {
	for in, want := range map[string]string{
		"feat/gemini-board": "feature/gemini-board",
		"bugfix/A_b":        "fix/a-b",
		"fix-login":         "fix/login",
		"claude/new-thing":  "feature/claude-new-thing",
		"wip":               "feature/wip",
		"Feature/":          "feature/work",
	} {
		got := SuggestBranch(in)
		if got != want || len(Branch(got)) != 0 {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
