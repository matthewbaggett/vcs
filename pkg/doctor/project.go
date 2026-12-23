package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// vcsTool is the mise key of this binary.
const vcsTool = "github:matthewbaggett/vcs"

func checkMise(o Options) Result {
	const name = "mise-pin"
	var path string
	for _, n := range []string{"mise.toml", ".mise.toml"} {
		if _, err := os.Stat(filepath.Join(o.Root, n)); err == nil {
			path = filepath.Join(o.Root, n)
			break
		}
	}
	if path == "" {
		return fix(name, "no mise.toml. Create one that pins vcs: \"%s\" = { version = \"<version>\", rename_exe = \"vcs\" }", vcsTool)
	}
	var doc struct {
		Tools map[string]any `toml:"tools"`
	}
	if _, err := toml.DecodeFile(path, &doc); err != nil {
		return fix(name, "%s is not valid TOML: %v. Repair the file", filepath.Base(path), err)
	}
	entry, found := doc.Tools[vcsTool]
	want := fmt.Sprintf("\"%s\" = { version = \"<version>\", rename_exe = \"vcs\" }", vcsTool)
	if !found {
		return fix(name, "%s does not pin vcs. Add under [tools]: %s", filepath.Base(path), want)
	}
	version, rename := "", ""
	switch v := entry.(type) {
	case string:
		version = v
	case map[string]any:
		version, _ = v["version"].(string)
		rename, _ = v["rename_exe"].(string)
	}
	if rename != "vcs" {
		return fix(name, "the vcs pin in %s has no rename_exe = \"vcs\", so the binary is not on PATH as vcs. Use: %s", filepath.Base(path), want)
	}
	if lower, own := olderThan(version, o.Version); lower {
		return warn(name, "the pin %s in %s is older than this binary %s. Bump the pin, then run: mise install", version, filepath.Base(path), own)
	}
	return ok(name, "%s pins vcs %s with rename_exe", filepath.Base(path), version)
}

var versionRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)`)

func parseVersion(s string) ([3]int, bool) {
	m := versionRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return [3]int{}, false
	}
	var v [3]int
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// olderThan tells whether the pin is below the version of this binary. A pin or a binary that is
// not a release number, such as latest or dev-abc1234, never counts as older.
func olderThan(pin, own string) (bool, string) {
	p, pok := parseVersion(pin)
	b, bok := parseVersion(own)
	if !pok || !bok {
		return false, own
	}
	for i := range p {
		if p[i] != b[i] {
			return p[i] < b[i], own
		}
	}
	return false, own
}

// hkStep is one step of an hk hook.
type hkStep struct{ name, command string }

func checkHk(o Options) []Result {
	const commit, push = "hk-pre-commit", "hk-pre-push"
	b, err := os.ReadFile(filepath.Join(o.Root, "hk.pkl"))
	if err != nil {
		msg := "no hk.pkl. Copy templates/hk.pkl from agent-standards to the project root, and enable its pre-push test step"
		return []Result{fix(commit, "%s", msg), fix(push, "%s", msg)}
	}
	hooks := parseHk(string(b))
	var out []Result
	var lint []string
	for _, s := range hooks["pre-commit"] {
		if s.command != "" && s.name != "vcs-installed" {
			lint = append(lint, s.name)
		}
	}
	if len(lint) == 0 {
		out = append(out, fix(commit, "hk.pkl has no pre-commit hook with a lint step. Add a step with a check command under hooks { [\"pre-commit\"] }. See templates/hk.pkl in agent-standards"))
	} else {
		out = append(out, ok(commit, "the pre-commit hook has %d lint step(s)", len(lint)))
	}
	var tests []string
	for _, s := range hooks["pre-push"] {
		if s.command != "" && testRe.MatchString(s.name+" "+s.command) {
			tests = append(tests, s.name)
		}
	}
	if len(tests) == 0 {
		out = append(out, fix(push, "hk.pkl has no pre-push hook with a test step. Uncomment the pre-push hook in hk.pkl, and set a test command. Comments do not count"))
	} else {
		out = append(out, ok(push, "the pre-push hook runs the test step %s", strings.Join(tests, ", ")))
	}
	return out
}

var testRe = regexp.MustCompile(`(?i)test|spec|pest|jest|vitest|coverage`)

func checkGitHooks(o Options) []Result {
	const pathName, installed = "git-hooks-path", "git-hooks-installed"
	if o.Git == nil {
		return []Result{fix(pathName, "git is not available, so doctor cannot read the hook settings")}
	}
	dir, err := o.Git("rev-parse", "--git-path", "hooks")
	if err != nil || dir == "" {
		return []Result{fix(pathName, "this directory is not a git checkout, so doctor cannot find the hooks")}
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(o.Root, dir)
	}
	var out []Result
	hp, _ := o.Git("config", "--get", "core.hooksPath")
	if hp == "" {
		out = append(out, ok(pathName, "core.hooksPath is not set"))
	} else if hookRunsHk(dir) {
		out = append(out, ok(pathName, "core.hooksPath is %s, and its hooks run hk", hp))
	} else {
		out = append(out, fix(pathName, "core.hooksPath is %s, and its hooks do not run hk, so the hk hooks never run. Unset it with the user's approval, then run: mise run hooks", hp))
	}
	if o.SkipInstalled {
		return out
	}
	var missing []string
	for _, h := range []string{"pre-commit", "pre-push"} {
		st, err := os.Stat(filepath.Join(dir, h))
		isFile := err == nil && !st.IsDir() && st.Mode()&0o111 != 0
		if !isFile && !hasConfigHook(o, h) {
			missing = append(missing, h)
		}
	}
	if len(missing) > 0 {
		return append(out, fix(installed, "the git hooks %s are not installed in %s or in git config. Ask the user, then run: mise run hooks", strings.Join(missing, " and "), dir))
	}
	return append(out, ok(installed, "pre-commit and pre-push are installed, as files in %s or as git config entries", dir))
}

// hasConfigHook tells whether git config holds an enabled hook for an event, as hk install writes it.
// It asks git, so a git that cannot run such an entry does not count it. An older git has no
// hook list command and fails here.
func hasConfigHook(o Options, event string) bool {
	list, err := o.Git("hook", "list", event)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(list, "\n") {
		// Git names the file in the hooks directory "hook from hookdir". The file check covers it.
		// Git puts a state word and a tab before the name of an entry that does not run.
		if l != "" && l != "hook from hookdir" && !strings.Contains(l, "\t") {
			return true
		}
	}
	return false
}

// hookRunsHk tells whether the pre-commit hook of a directory calls hk.
func hookRunsHk(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "pre-commit"))
	return err == nil && regexp.MustCompile(`\bhk\b`).Match(b)
}
