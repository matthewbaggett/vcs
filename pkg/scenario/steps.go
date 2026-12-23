package scenario

import (
	"os"
	"path/filepath"

	"git.grey.ooo/packages/vcs/pkg/session"
	"git.grey.ooo/packages/vcs/pkg/vault"
)

// Exit codes of the binary, as docs/Commands lists them.
const (
	ok     = 0
	fail   = 1
	usage  = 64
	lint   = 65
	nosess = 77
	fatal  = 128 // git says fatal, and vcs passes the code through
)

// git runs plain git in the work repository as a set-up.
func git(args ...string) func(*Rig) error {
	return func(r *Rig) error { return r.Git(r.Work, args...) }
}

// all runs several set-ups in order.
func all(fs ...func(*Rig) error) func(*Rig) error {
	return func(r *Rig) error {
		for _, f := range fs {
			if err := f(r); err != nil {
				return err
			}
		}
		return nil
	}
}

// edit writes a file, stages it, and makes a commit with no hooks.
func edit(name, text, msg string) func(*Rig) error {
	return func(r *Rig) error {
		if err := r.Write(name, text); err != nil {
			return err
		}
		return r.Commit(msg)
	}
}

// stage writes a file and stages it, and leaves the commit to the step.
func stage(name, text string) func(*Rig) error {
	return func(r *Rig) error { return r.Write(name, text) }
}

// Steps is the fixed scenario. The order matters: each step builds on the state of the one before.
func Steps() []Step {
	const host = "git.example.test" // a host that no step may reach
	return []Step{
		// Local verbs.
		{Title: "Version", Dir: "plain", Args: []string{"version"}, Exit: ok, Want: "dev"},
		{Title: "Help of one verb", Dir: "plain", Args: []string{"help", "version"}, Exit: ok, Want: "vcs version"},

		// Branches.
		{Title: "Branch create", Args: []string{"git", "branch", "create", "fix/one"}, Exit: ok, Want: "Switched to a new branch 'fix/one'"},
		{Title: "Branch create, bad name", Args: []string{"git", "branch", "create", "Bad_Name"}, Exit: fail, Want: "does not match type/short-description"},
		{Title: "Branch create, no name", Args: []string{"git", "branch", "create"}, Exit: usage, Want: "usage:"},

		// Commit and its guards.
		{Title: "Commit", Setup: stage("file.txt", "one\ntwo\n"), Args: []string{"git", "commit", "-m", "Add a second line"}, Exit: ok, Want: "check attribution: ok"},
		{Title: "Commit, hook bypass", Setup: stage("file.txt", "one\ntwo\nthree\n"), Args: []string{"git", "commit", "-m", "Add a third line", "--no-verify"}, Exit: usage, Want: "--no-verify skips the git hooks"},
		{Title: "Commit, credit line", Args: []string{"git", "commit", "-m", "Add a third line\n\nCo-Authored-By: Claude <noreply@anthropic.com>"}, Exit: lint, Want: "credit"},
		{Title: "Commit, lexi finding", Args: []string{"git", "commit", "-m", "His network looks good"}, Exit: lint, Want: "insensitive"},
		{Title: "Commit, no message", Args: []string{"git", "commit"}, Exit: fail, Want: "empty commit message"},
		{Title: "Commit again", Args: []string{"git", "commit", "-m", "Add a third line"}, Exit: ok, Want: "check prose: ok"},

		// Push and its guards.
		{Title: "Push, force", Args: []string{"git", "push", "--force"}, Exit: usage, Want: "force"},
		{Title: "Push, hook bypass", Args: []string{"git", "push", "--no-verify"}, Exit: usage, Want: "--no-verify"},
		{Title: "Push", Args: []string{"git", "push"}, Exit: ok, Want: "fix/one -> fix/one"},
		{Title: "Branch list", Args: []string{"git", "branch", "list"}, Exit: ok, Want: "fix/one"},

		// Rebase and merge on a pushed branch.
		{Title: "Rebase of a pushed branch", Args: []string{"git", "rebase", "main"}, Exit: fail, Want: "force-push"},
		{Title: "Rebase, interactive", Args: []string{"git", "rebase", "-i", "main"}, Exit: usage, Want: "interactive"},
		{Title: "Merge", Args: []string{"git", "merge", "main"}, Exit: ok, Want: "check not-default-branch: ok"},

		// The default branch.
		{Title: "Branch switch", Args: []string{"git", "branch", "switch", "main"}, Exit: ok, Want: "Switched to branch 'main'"},
		{Title: "Commit on main", Args: []string{"git", "commit", "--allow-empty", "-m", "Add nothing"}, Exit: fail, Want: "would land on main"},
		{Title: "Merge on main", Args: []string{"git", "merge", "fix/one"}, Exit: fail, Want: "would land on main"},
		{Title: "Rebase on main", Args: []string{"git", "rebase", "fix/one"}, Exit: fail, Want: "would land on main"},
		{Title: "Branch delete of main", Args: []string{"git", "branch", "delete", "main"}, Exit: fail, Want: "never delete the default branch"},

		// Rebase of a branch that origin does not hold.
		{Title: "Branch create from origin/main", Setup: edit("other.txt", "main\n", "Move main on"), Args: []string{"git", "branch", "create", "fix/local"}, Exit: ok, Want: "fix/local"},
		{Title: "Rebase", Setup: edit("local.txt", "local\n", "Add a local file"), Args: []string{"git", "rebase", "main"}, Exit: ok, Want: "Successfully rebased"},

		// A merge conflict, and the way out.
		{Title: "Merge, conflict", Setup: all(
			edit("other.txt", "local change\n", "Change other on the branch"),
			git("checkout", "-q", "main"),
			edit("other.txt", "main change\n", "Change other on main"),
			git("checkout", "-q", "fix/local"),
		), Args: []string{"git", "merge", "main"}, Exit: fail, Want: "CONFLICT"},
		{Title: "Merge, abort", Args: []string{"git", "merge", "--abort"}, Exit: ok},

		// Rename and delete.
		{Title: "Branch delete of the current branch", Args: []string{"git", "branch", "delete", "fix/local"}, Exit: fail, Want: "never delete the default branch"},
		{Title: "Branch rename", Args: []string{"git", "branch", "rename", "fix/local", "fix/renamed"}, Exit: ok},
		{Title: "Branch delete", Setup: git("checkout", "-q", "main"), Args: []string{"git", "branch", "delete", "fix/renamed", "--force"}, Exit: ok, Want: "Deleted branch"},

		// -C and a folder that is no repository.
		{Title: "Git -C of another folder", Dir: "plain", Args: []string{"git", "-C", "<work>", "branch", "list"}, Exit: ok, Want: "main"},
		{Title: "Commit outside a repository", Dir: "plain", Args: []string{"git", "commit", "-m", "Add nothing"}, Exit: fatal, Want: "not a git repository"},

		// Pull request and board verbs that fail before any call to the forge.
		{Title: "Pr rebase, no number", Dir: "plain", Args: []string{"pr", "rebase"}, Exit: usage, Want: "usage:"},
		{Title: "Pr rebase, no remote", Dir: "plain", Args: []string{"pr", "rebase", "7"}, Exit: fail, Want: "remote"},
		{Title: "Board add, no card", Dir: "plain", Args: []string{"board", "add", "5"}, Exit: usage, Want: "usage:"},
		{Title: "Board move, no card", Dir: "plain", Args: []string{"board", "move", "5", "Doing"}, Exit: usage, Want: "usage:"},

		// Session verbs. The first status finds no session, so it never calls the host.
		{Title: "Session status, none", Dir: "plain", Args: []string{"session", "status", "--host", host}, Exit: nosess, Want: "no good session"},
		{Title: "Session login, no password", Dir: "plain", Args: []string{"session", "login", "--host", host}, Exit: usage, Want: "VCS_PASSWORD"},
		{Title: "Session import, no cookie", Dir: "plain", Args: []string{"session", "import", "--host", host}, Exit: usage, Want: "usage:"},
		{Title: "Session logout", Dir: "plain", Setup: func(r *Rig) error {
			return session.Save(&vault.Vault{Dir: r.Config, KeyDir: vault.DefaultKeyDir(func(string) string { return "" }, filepath.Join(filepath.Dir(r.Config), "home"))}, host, "i_like_gitea", "cookie-value")
		}, Args: []string{"session", "logout", "--host", host}, Exit: ok, Want: "ok"},
		{Title: "Session logout, none", Dir: "plain", Args: []string{"session", "logout", "--host", host}, Exit: ok, Want: "ok"},

		// The pass-through verbs.
		{Title: "Lexi, finding", Dir: "plain", Args: []string{"lexi", "--stdin"}, Stdin: "His network looks good\n", Exit: fail, Want: "insensitive"},
		{Title: "Lexi, clean", Dir: "plain", Args: []string{"lexi", "--stdin"}, Stdin: "The network looks good.\n", Exit: ok},
		{Title: "Lexi, quiet", Dir: "plain", Args: []string{"lexi", "--stdin", "-q"}, Stdin: "His network looks good\n", Exit: fail},
		{Title: "Lexi, missing file", Dir: "plain", Args: []string{"lexi", "no-such-file.md"}, Exit: fail},
		{Title: "Alex, finding", Dir: "plain", Args: []string{"alex", "--stdin"}, Stdin: "His network looks good\n", Exit: fail, Want: "insensitive"},
		{Title: "Alex, clean", Dir: "plain", Args: []string{"alex", "--stdin"}, Stdin: "The network looks good.\n", Exit: ok},
		{Title: "Vale, clean", Dir: "plain", Setup: valeStyle, Args: valeArgs, Stdin: "A plain line.\n", Exit: ok, Want: "0 errors"},
		{Title: "Vale, finding", Dir: "plain", Args: valeArgs, Stdin: "A foo line.\n", Exit: fail, Want: "Avoid the word foo"},
		{Title: "Vale, missing config", Dir: "plain", Args: []string{"vale", "--config=<plain>/missing.ini", "--no-color", "--no-wrap", "--ext=.md", "-"}, Stdin: "A plain line.\n", Exit: 2, Want: "does not exist"},

		// The vale checker of a commit runs only when the repository holds a .vale.ini.
		{Title: "Commit with a vale config", Setup: all(
			git("checkout", "-q", "fix/one"),
			func(r *Rig) error {
				if err := os.WriteFile(filepath.Join(r.Work, ".vale.ini"), nil, 0o644); err != nil {
					return err
				}
				return r.Write("vale.txt", "A plain line.\n")
			},
		), Args: []string{"git", "commit", "-m", "Add a vale file"}, Exit: ok, Want: "check prose: ok"},
	}
}

// valeArgs run vale on stdin with the config of valeStyle.
var valeArgs = []string{"vale", "--config=<plain>/.vale.ini", "--no-color", "--no-wrap", "--ext=.md", "--no-global"}

// valeStyle writes a config and one rule that flags the word foo.
func valeStyle(r *Rig) error {
	rule := filepath.Join(r.Plain, "styles", "Demo", "Foo.yml")
	if err := os.MkdirAll(filepath.Dir(rule), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(rule, []byte("extends: existence\nmessage: Avoid the word foo.\nlevel: error\ntokens:\n  - foo\n"), 0o644); err != nil {
		return err
	}
	ini := "StylesPath = styles\nMinAlertLevel = suggestion\n\n[*.md]\nBasedOnStyles = Demo\n"
	return os.WriteFile(filepath.Join(r.Plain, ".vale.ini"), []byte(ini), 0o644)
}
