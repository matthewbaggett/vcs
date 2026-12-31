package doctor

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fixture describes one project on disk. It starts from testdata/good, which passes every check.
// Each case changes it.
type fixture struct {
	// files overrides a file of the project. The key is a path under the project root, or a path
	// that starts with ~/ for the home directory. An empty text deletes the file.
	files map[string]string
	// noGuard leaves out the guard hook file. unexecGuard makes it not executable.
	noGuard, unexecGuard bool
	// hooks lists the git hooks that exist. A nil list means pre-commit and pre-push.
	hooks []string
	// hooksPath is the value of core.hooksPath. The hooks then live in that directory.
	hooksPath string
	// hookText is the text of each hook in the hooks directory.
	hookText string
	// listed maps a hook event to the output of git hook list. An event with no entry fails.
	listed  map[string]string
	version string
	ci      bool
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "good", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) options(t *testing.T) Options {
	t.Helper()
	root, home := t.TempDir(), t.TempDir()
	files := map[string]string{
		".claude/settings.json": read(t, "claude-settings.json"),
		"mise.toml":             read(t, "mise.toml"),
		"hk.pkl":                read(t, "hk.pkl"),
	}
	for k, v := range f.files {
		files[k] = v
	}
	for name, text := range files {
		if text == "" {
			continue
		}
		path := filepath.Join(root, name)
		if rest, ok := strings.CutPrefix(name, "~/"); ok {
			path = filepath.Join(home, rest)
		}
		write(t, path, text, 0o644)
	}
	if !f.noGuard {
		mode := os.FileMode(0o755)
		if f.unexecGuard {
			mode = 0o644
		}
		write(t, filepath.Join(root, ".claude", "hooks", "vcs-guard.sh"), "#!/bin/sh\n", mode)
	}
	hooksDir := filepath.Join(root, ".git", "hooks")
	if f.hooksPath != "" {
		hooksDir = filepath.Join(root, f.hooksPath)
	}
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := f.hooks
	if hooks == nil {
		hooks = []string{"pre-commit", "pre-push"}
	}
	for _, h := range hooks {
		write(t, filepath.Join(hooksDir, h), "#!/bin/sh\n"+f.hookText, 0o755)
	}
	return Options{
		Root: root, Home: home, Version: f.version, SkipInstalled: f.ci,
		Git: func(args ...string) (string, error) {
			switch strings.Join(args, " ") {
			case "rev-parse --git-path hooks":
				return hooksDir, nil
			case "config --get core.hooksPath":
				if f.hooksPath == "" {
					return "", errors.New("unset")
				}
				return f.hooksPath, nil
			case "hook list pre-commit", "hook list pre-push":
				if out, ok := f.listed[args[2]]; ok {
					return out, nil
				}
				return "", errors.New("no hooks found")
			}
			return "", errors.New("unexpected git call")
		},
	}
}

type want struct {
	name   string
	status Status
	sub    string // text that the message holds
}

func find(r Report, name string) (Result, bool) {
	for _, x := range r.Results {
		if x.Name == name {
			return x, true
		}
	}
	return Result{}, false
}

func assertWants(t *testing.T, r Report, wants []want) {
	t.Helper()
	for _, w := range wants {
		got, ok := find(r, w.name)
		if !ok {
			t.Errorf("no check %q in the report:\n%s", w.name, r.Text())
			continue
		}
		if got.Status != w.status {
			t.Errorf("%s is %s, want %s: %s", w.name, got.Status, w.status, got.Message)
		}
		if !strings.Contains(got.Message, w.sub) {
			t.Errorf("%s message %q lacks %q", w.name, got.Message, w.sub)
		}
	}
}

// Each other check keeps its status in a case, so one case that breaks one thing proves that the
// rest still pass.
func assertOnly(t *testing.T, r Report, wants []want) {
	t.Helper()
	assertWants(t, r, wants)
	broken := map[string]bool{}
	for _, w := range wants {
		broken[w.name] = true
	}
	for _, x := range r.Results {
		if !broken[x.Name] && x.Status != OK {
			t.Errorf("an unrelated check is %s: %s: %s", x.Status, x.Name, x.Message)
		}
	}
}

func TestGoodProjectPasses(t *testing.T) {
	r := Run(fixture{}.options(t))
	if r.Failed() || r.Count(Warn) != 0 {
		t.Fatalf("the good fixture does not pass:\n%s", r.Text())
	}
	if !strings.HasPrefix(r.Text(), "VCS DOCTOR: 16 ok, 0 to fix.\n") {
		t.Errorf("header: %q", strings.SplitN(r.Text(), "\n", 2)[0])
	}
}

func TestSettingsCases(t *testing.T) {
	// The deny list of the good fixture, as a base for a case that drops one rule.
	cases := []struct {
		name  string
		f     fixture
		wants []want
	}{
		{"fj is not denied", fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(fj)", "Bash(fj *)")}},
			[]want{{"deny-fj", Fix, "Bash(fj), Bash(fj *)"}}},
		{"tea is not denied", fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(tea)", "Bash(tea *)")}},
			[]want{{"deny-tea", Fix, "Bash(tea)"}}},
		{"gt is not denied", fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(gt)", "Bash(gt *)")}},
			[]want{{"deny-gt", Fix, "Bash(gt), Bash(gt *)"}}},
		{"gh has no bare form", fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(gh)")}},
			[]want{{"deny-gh", Fix, "Bash(gh)"}}},
		{"git push is not denied", fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(git push)", "Bash(git push *)")}},
			[]want{{"deny-git-writes", Fix, "Bash(git push)"}}},
		{"git branch -D is not denied", fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(git branch -D*)")}},
			[]want{{"deny-git-writes", Fix, "Bash(git branch -D*)"}}},
		{"git checkout -b is not denied", fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(git checkout -b *)")}},
			[]want{{"deny-git-writes", Fix, "Bash(git checkout -b *)"}}},
		{"a broad rule covers the writes but blocks the reads", fixture{files: map[string]string{".claude/settings.json": `{"permissions":{"deny":["Bash(gh:*)","Bash(fj:*)","Bash(tea:*)","Bash(gt:*)","Bash(git *)"],"ask":["Bash(vcs *)","Bash(mise exec -- vcs *)"]},"hooks":` + hooksJSON + `}`}},
			[]want{{"deny-gh", OK, ""}, {"deny-git-writes", OK, ""}, {"git-reads-open", Fix, "git status"}}},
		{"the deny list sits in the local file", fixture{files: map[string]string{
			".claude/settings.json":       `{"permissions":{"ask":["Bash(vcs *)","Bash(mise exec -- vcs *)"]},"hooks":` + hooksJSON + `}`,
			".claude/settings.local.json": read(t, "claude-settings.json"),
		}}, nil},
		{"the guard hook is not registered", fixture{files: map[string]string{".claude/settings.json": dropHooks(t)}},
			[]want{{"guard-hook-registered", Fix, "PreToolUse"}, {"guard-hook-file", Fix, "no guard hook"}}},
		{"the guard hook matches another tool", fixture{files: map[string]string{".claude/settings.json": strings.Replace(read(t, "claude-settings.json"), `"matcher": "Bash"`, `"matcher": "Edit"`, 1)}},
			[]want{{"guard-hook-registered", Fix, "matcher Bash"}, {"guard-hook-file", Fix, ""}}},
		{"a matcher list that names Bash counts", fixture{files: map[string]string{".claude/settings.json": strings.Replace(read(t, "claude-settings.json"), `"matcher": "Bash"`, `"matcher": "Edit|Bash"`, 1)}}, nil},
		{"the guard hook file is missing", fixture{noGuard: true},
			[]want{{"guard-hook-file", Fix, "git submodule update --init"}}},
		{"the guard hook file is not executable", fixture{unexecGuard: true},
			[]want{{"guard-hook-file", Fix, "chmod +x"}}},
		{"the hook path holds a variable that doctor cannot resolve", fixture{files: map[string]string{".claude/settings.json": strings.Replace(read(t, "claude-settings.json"), `\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/vcs-guard.sh`, `$OTHER/vcs-guard.sh`, 1)}},
			[]want{{"guard-hook-file", Warn, "cannot resolve"}}},
		{"the bare git bypass is on in the project file", fixture{files: map[string]string{".claude/settings.json": strings.Replace(read(t, "claude-settings.json"), `"CLAUDE_CODE_ENABLE_TASKS": "1"`, `"AGENT_STANDARDS_BARE_GIT": "allow"`, 1)}},
			[]want{{"no-bypass", Fix, "AGENT_STANDARDS_BARE_GIT=allow in .claude/settings.json"}}},
		{"the bare git bypass is on in the user file", fixture{files: map[string]string{"~/.claude/settings.json": `{"env":{"AGENT_STANDARDS_BARE_GIT":"allow"}}`}},
			[]want{{"no-bypass", Fix, "~/.claude/settings.json"}}},
		{"the local file turns the bypass off again", fixture{files: map[string]string{
			"~/.claude/settings.json":     `{"env":{"AGENT_STANDARDS_BARE_GIT":"allow"}}`,
			".claude/settings.local.json": `{"env":{"AGENT_STANDARDS_BARE_GIT":"deny"}}`,
		}}, nil},
		{"the wiring guard is off", fixture{files: map[string]string{".claude/settings.local.json": `{"env":{"AGENT_STANDARDS_WIRING_GUARD":"off"}}`}},
			[]want{{"no-bypass", Fix, "AGENT_STANDARDS_WIRING_GUARD=off"}}},
		{"a skip hook value is on", fixture{files: map[string]string{".claude/settings.local.json": `{"env":{"HK_SKIP_HOOK":"1"}}`}},
			[]want{{"no-bypass", Fix, "HK_SKIP_HOOK=1"}}},
		{"a skip hook value is off", fixture{files: map[string]string{".claude/settings.local.json": `{"env":{"HK_SKIP_HOOK":"0"}}`}}, nil},
		{"hk is turned off", fixture{files: map[string]string{".claude/settings.local.json": `{"env":{"HK":"0"}}`}},
			[]want{{"no-bypass", Fix, "HK=0"}}},
		{"every hook is turned off", fixture{files: map[string]string{".claude/settings.local.json": `{"disableAllHooks":true}`}},
			[]want{{"no-bypass", Fix, "disableAllHooks in .claude/settings.local.json"}}},
		{"an allow rule matches git merge", fixture{files: map[string]string{"~/.claude/settings.json": `{"permissions":{"allow":["Bash(git merge *)"]}}`}},
			[]want{{"no-allow-conflict", Fix, "Bash(git merge *) (~/.claude/settings.json)"}}},
		{"an allow rule matches a tea read", fixture{files: map[string]string{".claude/settings.local.json": `{"permissions":{"allow":["Bash(tea issues *)"]}}`}},
			[]want{{"no-allow-conflict", Fix, "Bash(tea issues *)"}}},
		{"an allow rule matches a gh call in the legacy form", fixture{files: map[string]string{".claude/settings.local.json": `{"permissions":{"allow":["Bash(gh pr view:*)"]}}`}},
			[]want{{"no-allow-conflict", Fix, "Bash(gh pr view:*)"}}},
		{"an allow rule lets every command run", fixture{files: map[string]string{".claude/settings.local.json": `{"permissions":{"allow":["Bash"]}}`}},
			[]want{{"no-allow-conflict", Fix, "Bash (.claude/settings.local.json)"}}},
		{"a broad git allow rule matches a write", fixture{files: map[string]string{".claude/settings.local.json": `{"permissions":{"allow":["Bash(git *)"]}}`}},
			[]want{{"no-allow-conflict", Fix, "Bash(git *)"}}},
		{"allow rules for reads are fine", fixture{files: map[string]string{".claude/settings.local.json": `{"permissions":{"allow":["Bash(git status*)","Bash(vcs *)","Bash(go test*)","Skill(triage-loop)","Read(*)"]}}`}}, nil},
		{"a settings file is not valid JSON", fixture{files: map[string]string{".claude/settings.local.json": `{"env":`}},
			[]want{{"settings-files", Fix, ".claude/settings.local.json is not valid JSON"}}},
		{"the project has no settings file", fixture{files: map[string]string{".claude/settings.json": ""}},
			[]want{{"settings-files", Fix, "no Claude Code settings file"}, {"deny-gh", Fix, ""}, {"deny-fj", Fix, ""}, {"deny-tea", Fix, ""}, {"deny-gt", Fix, ""}, {"deny-git-writes", Fix, ""}, {"guard-hook-registered", Fix, ""}, {"guard-hook-file", Fix, ""}, {"merge-permission", Warn, "no permission rule covers"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := SettingsReport(c.f.options(t))
			if c.wants == nil {
				if r.Failed() || r.Count(Warn) != 0 {
					t.Fatalf("want every settings check ok:\n%s", r.Text())
				}
				return
			}
			assertOnly(t, r, c.wants)
		})
	}
}

const hooksJSON = `{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/vcs-guard.sh"}]}]}`

// dropRules returns the good settings with some deny rules removed.
func dropRules(t *testing.T, rules ...string) string {
	t.Helper()
	s := read(t, "claude-settings.json")
	for _, r := range rules {
		line := `      "` + r + `",` + "\n"
		if !strings.Contains(s, line) {
			t.Fatalf("the fixture has no rule %s", r)
		}
		s = strings.Replace(s, line, "", 1)
	}
	var check any
	if err := json.Unmarshal([]byte(s), &check); err != nil {
		t.Fatalf("the edit broke the JSON: %v", err)
	}
	return s
}

// dropHooks returns the good settings with no hooks block.
func dropHooks(t *testing.T) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(read(t, "claude-settings.json")), &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "hooks")
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMiseCases(t *testing.T) {
	cases := []struct {
		name  string
		f     fixture
		wants []want
	}{
		{"no mise.toml", fixture{files: map[string]string{"mise.toml": ""}}, []want{{"mise-pin", Fix, "no mise.toml"}}},
		{"vcs is not pinned", fixture{files: map[string]string{"mise.toml": "[tools]\nhk = \"2.13.0\"\n"}}, []want{{"mise-pin", Fix, "does not pin vcs"}}},
		{"the pin is a bare string", fixture{files: map[string]string{"mise.toml": "[tools]\n\"github:matthewbaggett/vcs\" = \"0.0.10\"\n"}}, []want{{"mise-pin", Fix, "rename_exe"}}},
		{"rename_exe names another program", fixture{files: map[string]string{"mise.toml": "[tools]\n\"github:matthewbaggett/vcs\" = { version = \"0.0.10\", rename_exe = \"v\" }\n"}}, []want{{"mise-pin", Fix, "rename_exe"}}},
		{"the pin is a table section", fixture{files: map[string]string{"mise.toml": "[tools.\"github:matthewbaggett/vcs\"]\nversion = \"0.0.10\"\nrename_exe = \"vcs\"\n"}}, nil},
		{"the file is .mise.toml", fixture{files: map[string]string{"mise.toml": "", ".mise.toml": read(t, "mise.toml")}}, nil},
		{"the pin is latest", fixture{files: map[string]string{"mise.toml": "[tools]\n\"github:matthewbaggett/vcs\" = { version = \"latest\", rename_exe = \"vcs\" }\n"}, version: "v0.0.20"}, nil},
		{"a dotted key", fixture{files: map[string]string{"mise.toml": "[settings]\npipx.uvx = true\n\n" + read(t, "mise.toml")}}, nil},
		{"the pin equals this binary", fixture{version: "v0.0.10"}, nil},
		{"the pin is above this binary", fixture{version: "v0.0.9"}, nil},
		{"the pin is below this binary", fixture{version: "v0.1.0"}, []want{{"mise-pin", Warn, "0.0.10 in mise.toml is older than this binary v0.1.0"}}},
		{"this binary is a dev build", fixture{version: "dev-abc1234"}, nil},
		{"mise.toml is not valid TOML", fixture{files: map[string]string{"mise.toml": "[tools\n"}}, []want{{"mise-pin", Fix, "not valid TOML"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := ProjectReport(c.f.options(t))
			if c.wants == nil {
				if r.Failed() || r.Count(Warn) != 0 {
					t.Fatalf("want every project check ok:\n%s", r.Text())
				}
				return
			}
			assertOnly(t, r, c.wants)
		})
	}
}

func TestHkCases(t *testing.T) {
	const head = "amends \"package://github.com/jdx/hk/releases/download/v2.1.0/hk@2.1.0#/Config.pkl\"\n"
	cases := []struct {
		name  string
		pkl   string
		wants []want
	}{
		{"no hk.pkl", "", []want{{"hk-pre-commit", Fix, "no hk.pkl"}, {"hk-pre-push", Fix, "no hk.pkl"}}},
		{"the pre-push hook is a comment", head + `
hooks {
    ["pre-commit"] {
        steps { ["lint"] { check = "shellcheck {{files}}" } }
    }
    // ["pre-push"] {
    //     steps {
    //         ["tests"] {
    //             check = "scripts/tests-for-changed.sh {{files}}"
    //         }
    //     }
    // }
}
`, []want{{"hk-pre-push", Fix, "Comments do not count"}}},
		{"the pre-push step runs no test", head + `
hooks {
    ["pre-commit"] { steps { ["lint"] { check = "shellcheck {{files}}" } } }
    ["pre-push"] { steps { ["build"] { check = "make build" } } }
}
`, []want{{"hk-pre-push", Fix, "test step"}}},
		{"the pre-push step has no command", head + `
hooks {
    ["pre-commit"] { steps { ["lint"] { check = "shellcheck {{files}}" } } }
    ["pre-push"] { steps { ["tests"] { glob = "*.go" } } }
}
`, []want{{"hk-pre-push", Fix, "test step"}}},
		{"there is no pre-commit hook", head + `
hooks {
    ["pre-push"] { steps { ["tests"] { check = "go test ./..." } } }
}
`, []want{{"hk-pre-commit", Fix, "lint step"}}},
		{"the pre-commit hook has only the vcs-installed step", head + `
hooks {
    ["pre-commit"] { steps { ["vcs-installed"] { check = "command -v vcs" } } }
    ["pre-push"] { steps { ["tests"] { check = "go test ./..." } } }
}
`, []want{{"hk-pre-commit", Fix, "lint step"}}},
		{"the pre-commit step is commented out", head + `
hooks {
    ["pre-commit"] {
        steps {
            // ["lint"] { check = "shellcheck {{files}}" }
        }
    }
    ["pre-push"] { steps { ["tests"] { check = "go test ./..." } } }
}
`, []want{{"hk-pre-commit", Fix, "lint step"}}},
		{"both hooks name a local mapping", head + `
local fast = new Mapping<String, Step> {
    ["gofmt"] { check = "gofmt -l ." }
}
local slow = new Mapping<String, Step> {
    ["unit"] { check = "go test ./..." }
}
hooks {
    ["pre-commit"] { steps = fast }
    ["pre-push"] { steps = slow }
}
`, nil},
		{"the test step is named by its command", head + `
hooks {
    ["pre-commit"] { steps { ["lint"] { check = "shellcheck {{files}}" } } }
    ["pre-push"] { steps { ["go"] { check = "go test ./..." } } }
}
`, nil},
		{"a comment marker sits inside a string", head + `
hooks {
    ["pre-commit"] { steps { ["lint"] { check = "echo // not a comment" } } }
    ["pre-push"] { steps { ["tests"] { check = "go test ./..." } } }
}
`, nil},
		{"a block comment hides the pre-push hook", head + `
hooks {
    ["pre-commit"] { steps { ["lint"] { check = "shellcheck {{files}}" } } }
    /* ["pre-push"] { steps { ["tests"] { check = "go test ./..." } } } */
}
`, []want{{"hk-pre-push", Fix, "test step"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := fixture{files: map[string]string{"hk.pkl": c.pkl}}
			r := ProjectReport(f.options(t))
			if c.wants == nil {
				if r.Failed() || r.Count(Warn) != 0 {
					t.Fatalf("want every project check ok:\n%s", r.Text())
				}
				return
			}
			assertOnly(t, r, c.wants)
		})
	}
}

func TestGitHookCases(t *testing.T) {
	cases := []struct {
		name  string
		f     fixture
		wants []want
		skip  string // a check that the report must not hold
	}{
		{"the pre-push hook is not installed", fixture{hooks: []string{"pre-commit"}},
			[]want{{"git-hooks-installed", Fix, "pre-push are not installed"}}, ""},
		{"no hook is installed", fixture{hooks: []string{"post-checkout"}},
			[]want{{"git-hooks-installed", Fix, "pre-commit and pre-push"}}, ""},
		{"a CI checkout has no installed hooks", fixture{hooks: []string{"post-checkout"}, ci: true}, nil, "git-hooks-installed"},
		{"git config holds both hooks, with no files", fixture{hooks: []string{}, listed: map[string]string{"pre-commit": "hk-pre-commit", "pre-push": "hk-pre-push"}}, nil, ""},
		{"git config holds one hook and a file holds the other", fixture{hooks: []string{"pre-push"}, listed: map[string]string{"pre-commit": "hk-pre-commit"}}, nil, ""},
		{"git config holds only the pre-commit hook", fixture{hooks: []string{}, listed: map[string]string{"pre-commit": "hk-pre-commit"}},
			[]want{{"git-hooks-installed", Fix, "pre-push are not installed"}}, ""},
		{"the config hooks are turned off", fixture{hooks: []string{}, listed: map[string]string{"pre-commit": "disabled\thk-pre-commit", "pre-push": "disabled\thk-pre-push"}},
			[]want{{"git-hooks-installed", Fix, "pre-commit and pre-push"}}, ""},
		{"git lists only a hook file that cannot run", fixture{hooks: []string{}, listed: map[string]string{"pre-commit": "hook from hookdir", "pre-push": "hook from hookdir"}},
			[]want{{"git-hooks-installed", Fix, "pre-commit and pre-push"}}, ""},
		{"core.hooksPath points at hooks that do not run hk", fixture{hooksPath: "custom-hooks"},
			[]want{{"git-hooks-path", Fix, "do not run hk"}}, ""},
		{"core.hooksPath points at hooks that run hk", fixture{hooksPath: "custom-hooks", hookText: "exec hk run pre-commit \"$@\"\n"}, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := ProjectReport(c.f.options(t))
			if c.skip != "" {
				if _, ok := find(r, c.skip); ok {
					t.Errorf("the report holds %s:\n%s", c.skip, r.Text())
				}
			}
			if c.wants == nil {
				if r.Failed() {
					t.Fatalf("want no fix:\n%s", r.Text())
				}
				return
			}
			assertOnly(t, r, c.wants)
		})
	}
	t.Run("git is not available", func(t *testing.T) {
		o := fixture{}.options(t)
		o.Git = nil
		assertWants(t, ProjectReport(o), []want{{"git-hooks-path", Fix, "git is not available"}})
	})
	t.Run("the directory is not a checkout", func(t *testing.T) {
		o := fixture{}.options(t)
		o.Git = func(...string) (string, error) { return "", errors.New("not a git repository") }
		assertWants(t, ProjectReport(o), []want{{"git-hooks-path", Fix, "not a git checkout"}})
	})
}

// isolateGit hides the git settings of the caller from a test that runs the real git.
func isolateGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_COMMON_DIR"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
}

func realGit(dir string) func(args ...string) (string, error) {
	return func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
}

// The real git reads the entries that hk install writes, in a checkout with no hook files.
func TestGitHooksInConfig(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	git := realGit(dir)
	mustGit := func(args ...string) {
		t.Helper()
		if _, err := git(args...); err != nil {
			t.Fatalf("git %s: %v", strings.Join(args, " "), err)
		}
	}
	mustGit("init", "-q")
	for _, h := range []string{"pre-commit", "pre-push"} {
		mustGit("config", "hook.hk-"+h+".command", "hk run "+h)
		mustGit("config", "hook.hk-"+h+".event", h)
	}
	if _, err := git("hook", "list", "pre-commit"); err != nil {
		t.Skip("this git does not run hooks from git config")
	}
	o := Options{Root: dir, Git: git}
	assertWants(t, ProjectReport(o), []want{{"git-hooks-installed", OK, "installed"}})
	mustGit("config", "hook.hk-pre-push.enabled", "false")
	assertWants(t, ProjectReport(o), []want{{"git-hooks-installed", Fix, "pre-push are not installed"}})
}

// A linked worktree keeps its hooks in the main repository. Doctor asks git, so it finds them.
func TestGitHooksInLinkedWorktree(t *testing.T) {
	isolateGit(t)
	tmp := t.TempDir()
	main, tree := filepath.Join(tmp, "main"), filepath.Join(tmp, "tree")
	git := func(dir string, args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	git(tmp, "init", "-q", "-b", "main", main)
	git(main, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "start")
	git(main, "worktree", "add", "-q", "-b", "fix/tree", tree)
	o := Options{Root: tree, Git: realGit(tree)}
	assertWants(t, ProjectReport(o), []want{{"git-hooks-installed", Fix, "not installed"}})
	for _, h := range []string{"pre-commit", "pre-push"} {
		write(t, filepath.Join(main, ".git", "hooks", h), "#!/bin/sh\n", 0o755)
	}
	r := ProjectReport(o)
	assertWants(t, r, []want{{"git-hooks-installed", OK, "installed"}, {"git-hooks-path", OK, ""}})
}

func TestReportOutput(t *testing.T) {
	f := fixture{files: map[string]string{".claude/settings.json": dropRules(t, "Bash(fj)", "Bash(fj *)")}, version: "v0.1.0"}
	r := Run(f.options(t))
	text := r.Text()
	for _, sub := range []string{
		"VCS DOCTOR: 14 ok, 1 to fix, 1 warning.\n",
		"  [FIX] deny-fj: add to permissions.deny in .claude/settings.json: Bash(fj), Bash(fj *).",
		"  [ok]  deny-gh: gh is blocked\n",
		"  [warn] mise-pin: ",
	} {
		if !strings.Contains(text, sub) {
			t.Errorf("the text lacks %q:\n%s", sub, text)
		}
	}
	if !r.Failed() || len(r.Fixes()) != 1 {
		t.Errorf("Failed=%v, fixes=%d", r.Failed(), len(r.Fixes()))
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"name":"deny-fj","status":"fix"`) {
		t.Errorf("json: %s", b)
	}
}

func TestMatching(t *testing.T) {
	cases := []struct {
		rule, cmd string
		want      bool
	}{
		{"Bash(gh *)", "gh pr list", true},
		{"Bash(gh *)", "gh", false},
		{"Bash(gh)", "gh", true},
		{"Bash(gh)", "gh pr", false},
		{"Bash(gh:*)", "gh", true},
		{"Bash(gh:*)", "gh pr list", true},
		{"Bash(gh:*)", "ghost", false},
		{"Bash(git branch -d*)", "git branch -d x", true},
		{"Bash(git branch -d*)", "git branch -D x", false},
		{"Bash(git * -f)", "git push -f", true},
		{"Bash(git * -f)", "git push -fx", false},
		{"Bash(*vcs-merge.sh *)", "bin/vcs-merge.sh 12", true},
		{"Bash", "anything at all", true},
		{"Read(*)", "gh", false},
	}
	for _, c := range cases {
		if got := matches(c.rule, c.cmd); got != c.want {
			t.Errorf("matches(%q, %q) = %v, want %v", c.rule, c.cmd, got, c.want)
		}
	}
}
