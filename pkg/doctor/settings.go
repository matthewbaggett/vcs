package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// The three settings files, from the weakest to the strongest. A later file wins for an env value.
const (
	userFile    = "~/.claude/settings.json"
	projectFile = ".claude/settings.json"
	localFile   = ".claude/settings.local.json"
)

type settingsJSON struct {
	Permissions struct {
		Allow []string `json:"allow"`
		Ask   []string `json:"ask"`
		Deny  []string `json:"deny"`
	} `json:"permissions"`
	AutoMode struct {
		ClassifyAllShell bool `json:"classifyAllShell"`
	} `json:"autoMode"`
	Env             map[string]any `json:"env"`
	DisableAllHooks bool           `json:"disableAllHooks"`
	Hooks           map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

type rule struct{ text, file string }

type hookRef struct{ matcher, command, file string }

// settings is the merge of the settings files.
type settings struct {
	deny, ask, allow []rule
	// classifyAllShell is the file that sets it, or "". Auto mode reads it from the user file.
	classifyAllShell string
	env              map[string]rule // the value goes in text. The file that set it goes in file.
	hooks            []hookRef
	disableAll       string // the file that turns every hook off, or ""
	files            int
}

// loadSettings reads the user, project, and local files. A file that does not exist is not an
// error. A file that is not valid JSON is a FIX.
func loadSettings(o Options) (*settings, []Result) {
	s := &settings{env: map[string]rule{}}
	var out []Result
	files := []struct{ name, path string }{
		{projectFile, filepath.Join(o.Root, ".claude", "settings.json")},
		{localFile, filepath.Join(o.Root, ".claude", "settings.local.json")},
	}
	if o.Home != "" {
		files = append([]struct{ name, path string }{{userFile, filepath.Join(o.Home, ".claude", "settings.json")}}, files...)
	}
	for _, f := range files {
		b, err := os.ReadFile(f.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			out = append(out, fix("settings-files", "%s cannot be read: %v. Fix the file permissions", f.name, err))
			continue
		}
		var j settingsJSON
		if err := json.Unmarshal(b, &j); err != nil {
			out = append(out, fix("settings-files", "%s is not valid JSON: %v. Repair the file", f.name, err))
			continue
		}
		s.files++
		for _, d := range j.Permissions.Deny {
			s.deny = append(s.deny, rule{d, f.name})
		}
		for _, a := range j.Permissions.Ask {
			s.ask = append(s.ask, rule{a, f.name})
		}
		if j.AutoMode.ClassifyAllShell && f.name == userFile {
			s.classifyAllShell = f.name
		}
		for _, a := range j.Permissions.Allow {
			s.allow = append(s.allow, rule{a, f.name})
		}
		for k, v := range j.Env {
			s.env[k] = rule{fmt.Sprint(v), f.name}
		}
		if j.DisableAllHooks {
			s.disableAll = f.name
		}
		for _, e := range j.Hooks["PreToolUse"] {
			for _, h := range e.Hooks {
				s.hooks = append(s.hooks, hookRef{e.Matcher, h.Command, f.name})
			}
		}
	}
	if s.files == 0 {
		out = append(out, fix("settings-files", "no Claude Code settings file found. Create %s with the deny list and the guard hook. See templates/vcs-guard.settings.json in agent-standards", projectFile))
	}
	return s, out
}

// bashPattern returns the command pattern of a Bash rule. A rule of another tool gives false. The
// bare rule `Bash` matches every command.
func bashPattern(r string) (string, bool) {
	r = strings.TrimSpace(r)
	if r == "Bash" {
		return "*", true
	}
	if strings.HasPrefix(r, "Bash(") && strings.HasSuffix(r, ")") {
		return r[len("Bash(") : len(r)-1], true
	}
	return "", false
}

// matches tells whether a Bash rule matches a command. `*` matches any text. A trailing `:*`
// matches the command alone, or the command with arguments.
func matches(ruleText, cmd string) bool {
	p, ok := bashPattern(ruleText)
	if !ok {
		return false
	}
	if base, legacy := strings.CutSuffix(p, ":*"); legacy {
		return glob(base, cmd) || glob(base+" *", cmd)
	}
	return glob(p, cmd)
}

// glob matches s against a pattern in which `*` stands for any text.
func glob(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return strings.HasSuffix(s, last) && len(s) >= len(last)
}

// denied tells whether a deny rule matches the command.
func (s *settings) denied(cmd string) bool {
	for _, d := range s.deny {
		if matches(d.text, cmd) {
			return true
		}
	}
	return false
}

// wanted is one deny rule that the project must hold, with a command that the rule must block.
type wanted struct{ rule, sample string }

func both(cmd string) []wanted {
	return []wanted{{"Bash(" + cmd + ")", cmd}, {"Bash(" + cmd + " *)", cmd + " x"}}
}

func forgeCLI(name string) []wanted { return both(name) }

// gitWrites is the list of git write verbs. A read such as status, log, diff, show, and fetch is
// not on it.
func gitWrites() []wanted {
	w := []wanted{}
	for _, v := range []string{"commit", "push", "merge", "rebase"} {
		w = append(w, both("git "+v)...)
	}
	w = append(w,
		wanted{"Bash(git commit --no-verify*)", "git commit --no-verify -m x"},
		wanted{"Bash(git push --force*)", "git push --force origin x"},
		wanted{"Bash(git push -f*)", "git push -f origin x"},
		wanted{"Bash(git push --no-verify*)", "git push --no-verify origin x"},
	)
	for _, f := range []string{"-d", "-D", "-m", "-M", "-c", "-C"} {
		w = append(w, wanted{"Bash(git branch " + f + "*)", "git branch " + f + " x"})
	}
	w = append(w,
		wanted{"Bash(git branch --delete*)", "git branch --delete x"},
		wanted{"Bash(git branch --move*)", "git branch --move x"},
		wanted{"Bash(git branch --copy*)", "git branch --copy x"},
		wanted{"Bash(git branch --set-upstream*)", "git branch --set-upstream-to=origin/x"},
		wanted{"Bash(git branch -u*)", "git branch -u origin/x"},
		wanted{"Bash(git switch -c *)", "git switch -c x"},
		wanted{"Bash(git switch -C *)", "git switch -C x"},
		wanted{"Bash(git checkout -b *)", "git checkout -b x"},
		wanted{"Bash(git checkout -B *)", "git checkout -B x"},
	)
	return w
}

// gitReads are the commands that must stay open.
var gitReads = []string{"git status", "git log --oneline", "git diff", "git show HEAD", "git fetch origin"}

// missing returns the rules of a list that the deny list does not cover.
func (s *settings) missing(list []wanted) []string {
	var out []string
	for _, w := range list {
		if !s.denied(w.sample) {
			out = append(out, w.rule)
		}
	}
	return out
}

func checkDeny(s *settings) []Result {
	var out []Result
	for _, tool := range []string{"gh", "fj", "tea", "gt"} {
		name := "deny-" + tool
		if m := s.missing(forgeCLI(tool)); len(m) > 0 {
			out = append(out, fix(name, "add to permissions.deny in %s: %s. Use vcs for every %s read and write", projectFile, strings.Join(m, ", "), tool))
		} else {
			out = append(out, ok(name, "%s is blocked", tool))
		}
	}
	if m := s.missing(gitWrites()); len(m) > 0 {
		out = append(out, fix("deny-git-writes", "add to permissions.deny in %s: %s. See templates/vcs-guard.settings.json in agent-standards", projectFile, strings.Join(m, ", ")))
	} else {
		out = append(out, ok("deny-git-writes", "every git write verb is blocked"))
	}
	var blocked []string
	for _, c := range gitReads {
		if s.denied(c) {
			blocked = append(blocked, c)
		}
	}
	if len(blocked) > 0 {
		out = append(out, fix("git-reads-open", "a deny rule blocks %s. Narrow the rule, so that status, log, diff, show, and fetch stay open", strings.Join(blocked, ", ")))
	} else {
		out = append(out, ok("git-reads-open", "status, log, diff, show, and fetch stay open"))
	}
	return out
}

// guardPath finds the path of vcs-guard.sh in a hook command. The second value is false when the
// path holds a variable that doctor cannot resolve.
func guardPath(command, root, home string) (string, bool) {
	for _, f := range strings.Fields(command) {
		f = strings.NewReplacer(`"`, "", `'`, "").Replace(f)
		if !strings.Contains(f, "vcs-guard.sh") {
			continue
		}
		f = strings.NewReplacer("${CLAUDE_PROJECT_DIR}", root, "$CLAUDE_PROJECT_DIR", root, "${HOME}", home, "$HOME", home).Replace(f)
		if rest, tilde := strings.CutPrefix(f, "~/"); tilde {
			f = filepath.Join(home, rest)
		}
		if strings.Contains(f, "$") {
			return f, false
		}
		if !filepath.IsAbs(f) {
			f = filepath.Join(root, f)
		}
		return f, true
	}
	return "", false
}

// matchesBash tells whether a hook matcher covers the Bash tool.
func matchesBash(m string) bool {
	if m == "" || m == "*" {
		return true
	}
	for _, p := range strings.Split(m, "|") {
		if strings.TrimSpace(p) == "Bash" {
			return true
		}
	}
	return false
}

func checkGuardHook(o Options, s *settings) []Result {
	const reg, file = "guard-hook-registered", "guard-hook-file"
	var found []hookRef
	for _, h := range s.hooks {
		if matchesBash(h.matcher) && strings.Contains(h.command, "vcs-guard.sh") {
			found = append(found, h)
		}
	}
	if len(found) == 0 {
		return []Result{
			fix(reg, "no PreToolUse hook with the matcher Bash runs vcs-guard.sh. Add one to %s. See templates/vcs-guard.settings.json in agent-standards", projectFile),
			fix(file, "no guard hook is registered, so there is no file to check"),
		}
	}
	out := []Result{ok(reg, "a PreToolUse hook with the matcher Bash runs vcs-guard.sh (%s)", found[0].file)}
	var problem string
	for _, h := range found {
		p, resolved := guardPath(h.command, o.Root, o.Home)
		if !resolved {
			return append(out, warn(file, "the hook path %s holds a variable that doctor cannot resolve. Check the file by hand", p))
		}
		st, err := os.Stat(p)
		switch {
		case err != nil:
			problem = fmt.Sprintf("%s does not exist, or it is a link to nothing. Run: git submodule update --init", p)
		case st.IsDir() || st.Mode()&0o111 == 0:
			problem = fmt.Sprintf("%s is not executable. Run: chmod +x %s", p, p)
		default:
			return append(out, ok(file, "%s exists and is executable", p))
		}
	}
	return append(out, fix(file, "%s", problem))
}

// Bypass names. A guard key turns a guard off when its value is an off word. A skip key turns a
// hook off when its value is an on word.
var (
	guardKeyRe = regexp.MustCompile(`(?i)(BARE_GIT|WIRING_GUARD|VCS_GUARD|VCS_DOCTOR|VCS_AWARENESS)$|^(HK|HUSKY)$`)
	skipKeyRe  = regexp.MustCompile(`(?i)(NO_VERIFY|SKIP_HOOK|HK_SKIP|BYPASS)`)
	offWords   = map[string]bool{"allow": true, "off": true, "0": true, "false": true, "no": true, "disable": true, "disabled": true}
	quietWords = map[string]bool{"": true, "0": true, "false": true, "no": true, "off": true, "deny": true}
)

func isBypass(key, val string) bool {
	v := strings.ToLower(strings.TrimSpace(val))
	if guardKeyRe.MatchString(key) {
		return offWords[v]
	}
	if skipKeyRe.MatchString(key) {
		return !quietWords[v]
	}
	return false
}

func checkBypass(s *settings) []Result {
	const name = "no-bypass"
	var bad []string
	for k, v := range s.env {
		if isBypass(k, v.text) {
			bad = append(bad, fmt.Sprintf("env %s=%s in %s", k, v.text, v.file))
		}
	}
	if s.disableAll != "" {
		bad = append(bad, "disableAllHooks in "+s.disableAll)
	}
	if len(bad) == 0 {
		return []Result{ok(name, "no env value or setting turns a guard off")}
	}
	sort.Strings(bad)
	return []Result{fix(name, "remove %s. Each one turns a guard off", strings.Join(bad, "; "))}
}

// checkAllow finds an allow rule that matches a command that the project must deny.
func checkAllow(s *settings) []Result {
	const name = "no-allow-conflict"
	all := slices.Concat(forgeCLI("gh"), forgeCLI("fj"), forgeCLI("tea"), forgeCLI("gt"), gitWrites())
	var bad []string
	for _, a := range s.allow {
		p, isBash := bashPattern(a.text)
		if !isBash {
			continue
		}
		conflict := false
		example := strings.ReplaceAll(strings.TrimSuffix(p, ":*"), "*", "x")
		for _, w := range all {
			if matches(a.text, w.sample) || matches(w.rule, example) {
				conflict = true
				break
			}
		}
		if conflict {
			bad = append(bad, fmt.Sprintf("%s (%s)", a.text, a.file))
		}
	}
	if len(bad) == 0 {
		return []Result{ok(name, "no allow rule matches a denied command")}
	}
	return []Result{fix(name, "remove from permissions.allow: %s. Each rule matches a command that the deny list blocks", strings.Join(bad, ", "))}
}
