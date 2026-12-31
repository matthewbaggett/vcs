// Package toolguard checks one tool call of Claude Code before it runs. It holds the rules of
// hooks/vcs-guard.sh and hooks/mcp-write-guard.sh of agent-standards, and keeps their refusal
// texts. It fails open on input that it can not read, as the scripts do.
package toolguard

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/lint"
)

// Env is what the guard reads around the call.
type Env struct {
	Getenv func(string) string
	// Dir is the folder of the process. A call with no folder of its own runs there.
	Dir string
}

type call struct {
	Tool  string         `json:"tool_name"`
	Input map[string]any `json:"tool_input"`
	Cwd   string         `json:"cwd"`
}

// Run reads one call as JSON and writes a deny decision when a rule refuses it. It writes
// nothing for a call that passes.
func Run(ctx context.Context, in io.Reader, out io.Writer, env Env) error {
	var c call
	raw, err := io.ReadAll(in)
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return nil
	}
	reason := Check(ctx, c.Tool, c.Input, c.Cwd, env)
	if reason == "" {
		return nil
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason,
	}})
}

// Check returns why it refuses the call, or empty.
func Check(ctx context.Context, tool string, input map[string]any, cwd string, env Env) string {
	if strings.HasPrefix(tool, "mcp__") {
		return checkMCP(tool, input)
	}
	cmd, _ := input["command"].(string)
	if cmd == "" {
		return ""
	}
	if st, err := os.Stat(cwd); cwd == "" || err != nil || !st.IsDir() {
		cwd = env.Dir
	}
	g := &guard{ctx: ctx, env: env, cwd: cwd, cmd: cmd, orig: cmd}
	stripped := strings.NewReplacer(`"`, "", `'`, "", `\`, "").Replace(cmd)
	g.stripped = stripped
	if !g.mentions("gh", "git", "curl", "tea", "gt", "fj", "forgejo", "vcs") {
		return ""
	}
	return g.check()
}

type guard struct {
	ctx                  context.Context
	env                  Env
	cwd, cmd, orig       string
	stripped, projectDir string
}

func (g *guard) mentions(names ...string) bool {
	for _, n := range names {
		if strings.Contains(g.stripped, n) {
			return true
		}
	}
	return false
}

// has reports a line of the command that matches the pattern. It reads line by line, as grep does.
func (g *guard) has(pattern *regexp.Regexp) bool {
	for _, line := range strings.Split(g.cmd, "\n") {
		if pattern.MatchString(line) {
			return true
		}
	}
	return false
}

const (
	boundary = "(^|[;&|(`])[[:space:]]*"
	gitWord  = `git([[:space:]]+-[Cc][[:space:]]+[^[:space:]]+|[[:space:]]+--[a-z-]+(=[^[:space:]]+)?)*[[:space:]]+`
	rest     = `[^;&|]*`
)

var (
	vcsGitHasRe = re(boundary + "(sudo[[:space:]]+)?([^[:space:];&|(`]*/)?vcs[[:space:]]+git[[:space:]]")
	vcsGitRe    = re("(?m)(^|[;&|(`])(\\s*(?:sudo\\s+)?)(?:[^\\s;&|(`]*/)?vcs\\s+git(\\s)")
	ghRe        = re(boundary + `(sudo[[:space:]]+)?gh[[:space:]]`)
	scriptCall  = re("(tools/forgejo/[A-Za-z0-9_-]+|bin/vcs-[A-Za-z0-9_-]+|forgejo-[A-Za-z0-9_-]+)\\.sh|(^|[;&|(`[:space:]/])vcs[[:space:]]+(git|pr|issue|comment|label|milestone|time|attach|package|secret|board|ci|workflow)([[:space:]]|$)")
	setsPath    = re("(^|[^A-Za-z0-9_./-])PATH\\+?=|(^|[;&|(`[:space:]])env[[:space:]]+(-[a-zA-Z]*i|--ignore-environment)([[:space:]]|$)")
	forceFlag   = re(gitWord + "push" + rest + `[[:space:]](--force|--force-with-lease|--force-if-includes|-[a-zA-Z]*f[a-zA-Z]*)([[:space:]=]|$)`)
	forceRef    = re(gitWord + "push" + rest + `[[:space:]]\+[^[:space:]]+`)
	noVerify    = re(gitWord + "(commit|push|merge|rebase|am)" + rest + "[[:space:]]--no-verify")
	shortVerify = re(gitWord + "commit" + rest + `[[:space:]]-[a-zA-Z]*n[a-zA-Z]*([[:space:]]|$)`)
	writeGit    = re(gitWord + `(commit|push)([[:space:]]|$)`)
	commitGit   = re(gitWord + `commit([[:space:]]|$)`)
	gitDirRe    = re(`git\s+-C\s+["']?([^"'\s]+)`)
	redirectRe  = re(`\d*[<>]&\d*-?`)
	bothRe      = re(`&>>?`)
	trailerRe   = re(`(?i)Co-Authored-By:.*(Claude|Anthropic)|noreply@anthropic\.com|Generated with \[?Claude|🤖`)
)

func (g *guard) check() string {
	// A direct `vcs git <verb>` gets the checks of `git <verb>`.
	if g.mentions("vcs") && g.has(vcsGitHasRe) {
		g.cmd = vcsGitRe.ReplaceAllString(g.cmd, "${1}${2}git${3}")
	}
	for _, rule := range []func() string{g.gh, g.curl, g.path, g.chain, g.push, g.bareGit, g.wiring, g.commit, g.tracker} {
		if reason := rule(); reason != "" {
			return reason
		}
	}
	return ""
}

func (g *guard) gh() string {
	if g.mentions("gh") && g.has(ghRe) {
		return "gh talks to the GitHub mirror. Forgejo (git.grey.ooo) is canonical: run the vcs binary directly, as vcs <noun> <verb> (vcs issue, vcs pr, vcs comment, vcs ci, and so on). VCS.md § Ground rules, and docs/Topics/Forgejo-Scripts.md."
	}
	return ""
}

func (g *guard) curl() string {
	if !g.mentions("curl") {
		return ""
	}
	seg := curlWrite(g.cmd, g.cmd)
	if seg == "" {
		return ""
	}
	return "A direct curl write to git.grey.ooo skips the prose lint that the Forgejo scripts force. Use " + curlUse(seg) + " instead. It lints the text, then sends it. A curl GET stays allowed. See docs/Topics/Forgejo-Scripts.md."
}

func (g *guard) path() string {
	if g.mentions("forgejo", "vcs") && g.has(scriptCall) && g.has(setsPath) {
		return "This command sets PATH in the same line as a vcs command or a Forgejo script. The tools find the prose linter by a path from their own folder, and a PATH override is the last way to swap in a fake tool. Run the command with no PATH change. If a tool is missing, fix the real PATH in your shell setup. See docs/Topics/Forgejo-Scripts.md."
	}
	return ""
}

// commitChain reports a command that holds a commit and any other step.
func commitChain(cmd string) bool {
	s := substRe.ReplaceAllString(dropHeredocs(cmd), "")
	s = bothRe.ReplaceAllString(redirectRe.ReplaceAllString(s, ""), "")
	commit, steps := false, 0
	for _, seg := range segments(s) {
		if strings.TrimSpace(seg) == "" {
			continue
		}
		steps++
		_, t := words(seg)
		i := 0
		for i < len(t) && (oneOf(t[i], chainPrefixes...) || strings.HasPrefix(t[i], "-") || strings.Contains(t[i], "=")) {
			i++
		}
		if i >= len(t) {
			continue
		}
		switch base(t[i]) {
		case "git":
			if k := subcommand(t, i); k < len(t) && t[k] == "commit" {
				commit = true
			}
		case "vcs-commit.sh":
			commit = true
		}
	}
	return commit && steps > 1
}

// subcommand is the index of the git subcommand after the git word at i.
func subcommand(t []string, i int) int {
	k := i + 1
	for k < len(t) && strings.HasPrefix(t[k], "-") {
		if t[k] == "-C" || t[k] == "-c" {
			k++
		}
		k++
	}
	return k
}

func (g *guard) chain() string {
	if g.mentions("git", "vcs-commit.sh") && commitChain(g.cmd) {
		return "A commit must run alone. This command holds `git commit` (or `vcs git commit`, or vcs-commit.sh) together with another step. A chain can skip the commit and still run a later step, such as a push. Run the commit as its own Bash call, read its full exit status and output, then run the next step in a new call. A `tail` of the output is not a read of the result. VCS.md § Run the commit alone."
	}
	return ""
}

func (g *guard) push() string {
	if !g.mentions("git") {
		return ""
	}
	if g.has(forceFlag) || g.has(forceRef) {
		return "Force-push is off the table in both modes. Update the PR with new commits on top. To fix a conflict, merge origin/main and push. VCS.md § Working agreement mode."
	}
	if g.has(noVerify) || g.has(shortVerify) {
		return "--no-verify skips the git hooks, which run the same steps as CI. Fix what the hook reports. VCS.md § Before you commit."
	}
	return ""
}

var (
	switchNew  = re(`^(-c|-C|--create|--force-create)$|^--(create|force-create)=`)
	branchEdit = re(`^(-[dDmMcCu]+|--delete|--move|--copy|--set-upstream-to|--set-upstream|--unset-upstream|-f|--force|--edit-description|--track|--no-track)(=.*)?$`)
	branchList = re(`^(-l|--list|-a|--all|-r|--remotes|-v|-vv|--verbose|--show-current|--contains|--no-contains|--merged|--no-merged|--points-at|--sort|--format|--column|--no-column|--omit-empty)(=.*)?$`)
)

// bareWrite returns the word of the first bare git write in a command, or empty.
func bareWrite(s string) string {
	for _, seg := range segments(s) {
		for _, in := range inner(seg) {
			if r := bareWrite(in); r != "" {
				return r
			}
		}
		raw, t := words(seg)
		i := commandWord(t)
		if i >= len(t) {
			continue
		}
		b := base(t[i])
		if shellRe.MatchString(b) {
			for _, r := range raw[i+1:] {
				if got := bareWrite(unquote(r)); got != "" {
					return got
				}
			}
			continue
		}
		k := subcommand(t, i)
		if b != "git" || k >= len(t) {
			continue
		}
		sub, a := t[k], t[k+1:]
		match := func(r *regexp.Regexp) bool {
			for _, x := range a {
				if r.MatchString(x) {
					return true
				}
			}
			return false
		}
		switch sub {
		case "commit", "push", "merge", "rebase":
			return sub
		case "switch":
			if match(switchNew) {
				return "branch"
			}
		case "checkout":
			if oneOf("-b", a...) || oneOf("-B", a...) {
				return "branch"
			}
		case "branch":
			if match(branchEdit) {
				return "branch"
			}
			if match(branchList) {
				continue
			}
			for _, x := range a {
				if !strings.HasPrefix(x, "-") {
					return "branch"
				}
			}
		}
	}
	return ""
}

var bareUse = map[string]string{
	"commit": "vcs git [-C <dir>] commit <git commit arguments>. It checks the branch, the message, and the wiring, then commits",
	"push":   "vcs git [-C <dir>] push [<git push arguments>]. It refuses a force-push, checks the wiring, then pushes",
	"merge":  "vcs git [-C <dir>] merge <git merge arguments>. It refuses a merge on main, checks the message, then merges",
	"rebase": "vcs git [-C <dir>] rebase <git rebase arguments>. It refuses a rebase of a pushed branch, then rebases",
	"branch": "vcs git [-C <dir>] branch create|switch|rename|delete|list. It checks the branch name, then runs the git command",
}

func (g *guard) bareGit() string {
	if g.env.Getenv("AGENT_STANDARDS_BARE_GIT") == "allow" || !g.mentions("git") {
		return ""
	}
	// The command as written: a real `vcs git` call is the checked form.
	word := bareWrite(dropHeredocs(g.orig))
	if word == "" {
		return ""
	}
	return "A bare git " + word + " skips the checks of the vcs binary and the full result it prints. Use " + bareUse[word] + ". Read-only git commands (status, log, diff, show, fetch) stay open. See docs/Topics/Controlled-Scripts.md. To turn this refusal off on purpose, set AGENT_STANDARDS_BARE_GIT=allow in the settings env block."
}

// output runs a program in a folder and returns its output, both streams in one.
func (g *guard) output(dir string, env []string, name string, args ...string) (string, bool) {
	var out bytes.Buffer
	cmd := exec.CommandContext(g.ctx, name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return strings.TrimRight(out.String(), "\n"), err == nil
}

// topOf walks up from dir to the first folder with a .git entry. It returns empty with none.
func topOf(dir string) string {
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ""
	}
	for d, err = filepath.Abs(d); err == nil && d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
	}
	return ""
}

// worktreeTop is the top of dir when dir is in a linked worktree, or empty.
func (g *guard) worktreeTop(dir string) string {
	resolve := func(flag string) string {
		p, ok := g.output(dir, nil, "git", "rev-parse", flag)
		if !ok {
			return ""
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		p, err := filepath.EvalSymlinks(p)
		if err != nil {
			return ""
		}
		return p
	}
	gd, common := resolve("--git-dir"), resolve("--git-common-dir")
	if gd == "" || common == "" || gd == common {
		return ""
	}
	return topOf(dir)
}

// repository is the folder that all worktrees of the repository of dir share. It is empty with
// no repository.
func (g *guard) repository(dir string) string {
	p, ok := g.output(dir, nil, "git", "rev-parse", "--git-common-dir")
	if !ok {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	p, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return p
}

// own reports whether dir belongs to the project of the session: the same repository as
// CLAUDE_PROJECT_DIR, or that folder itself. The guard runs a script of such a folder only,
// because a script of another checkout runs before the person approves the command. With no
// CLAUDE_PROJECT_DIR, the guard has no project to compare, and each folder counts.
func (g *guard) own(dir string) bool {
	project := g.env.Getenv("CLAUDE_PROJECT_DIR")
	if project == "" {
		return true
	}
	if r := g.repository(project); r != "" {
		return g.repository(dir) == r
	}
	a, errA := filepath.EvalSymlinks(project)
	b, errB := filepath.EvalSymlinks(dir)
	return errA == nil && errB == nil && a == b
}

// project is the tree that holds the lint settings and the branch script.
func (g *guard) project() string {
	if g.projectDir == "" {
		if top := g.worktreeTop(g.cwd); top != "" && g.own(top) {
			g.projectDir = top
		}
	}
	if g.projectDir == "" {
		g.projectDir = g.env.Getenv("CLAUDE_PROJECT_DIR")
	}
	if g.projectDir == "" {
		g.projectDir = g.cwd
	}
	return g.projectDir
}

func (g *guard) join(dir string) string {
	if dir == "" {
		return g.cwd
	}
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(g.cwd, dir)
}

// gitDir is the folder that the git command acts on: the -C target, else the folder of the call.
func (g *guard) gitDir() string {
	if m := gitDirRe.FindStringSubmatch(g.cmd); m != nil {
		return g.join(m[1])
	}
	return g.cwd
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func wiringOf(tree string) string {
	if p := filepath.Join(tree, ".claude", "agent-standards", "hooks", "check-wiring.sh"); isFile(p) {
		return p
	}
	if _, err := os.Stat(filepath.Join(tree, ".claude", "agent-standards")); err != nil && isFile(filepath.Join(tree, "bin", "install.sh")) {
		if p := filepath.Join(tree, "hooks", "check-wiring.sh"); isFile(p) {
			return p
		}
	}
	return ""
}

func (g *guard) wiring() string {
	if g.env.Getenv("AGENT_STANDARDS_WIRING_GUARD") == "off" || !g.mentions("git") || !g.has(writeGit) {
		return ""
	}
	g.project()
	dir := g.gitDir()
	tree := topOf(dir)
	which := "the checkout this command runs in"
	from := tree
	if from == "" {
		from = dir
	}
	// A linked worktree never falls back to the project folder. That names the main checkout.
	if (tree == "" || wiringOf(tree) == "") && g.worktreeTop(from) == "" {
		tree = g.project()
		which = "the project directory (CLAUDE_PROJECT_DIR), because the checkout this command runs in has no check-wiring.sh"
	}
	script := wiringOf(tree)
	if script == "" || !g.own(tree) {
		return ""
	}
	out, ok := g.output(tree, []string{"CLAUDE_PROJECT_DIR=" + tree}, "bash", script, "--ci")
	if ok {
		return ""
	}
	return out + "\nChecked: " + tree + " (" + which + ").\nFix the wiring in that directory first: run " + tree + "/.claude/agent-standards/bin/install.sh, read what it changed, and commit .claude/ with any submodule bump. If the message names a missing import or quality gate, fix the root CLAUDE.md instead. A hook refusal is a stop, so quote this message and that directory in your report. README.md § Session-start wiring check."
}

var cmdFileRe = re(`\$\(\s*(?:cat\s+|<\s*)["']?([^"')\s]+)`)

// message collects the text of the given flags: quoted values, then the named files.
func (g *guard) message(inline, files string) string {
	var out strings.Builder
	for _, m := range re(`(?:^|\s)(?:`+inline+`)(?:=|\s+)(?:"((?:[^"\\]|\\.)*)"|'([^']*)')`).FindAllStringSubmatch(g.cmd, -1) {
		out.WriteString(m[1] + m[2] + "\n\n")
	}
	found := cmdFileRe.FindAllStringSubmatch(g.cmd, -1)
	found = append(found, re(`(?:^|\s)(?:`+files+`)(?:=|\s+)["']?([^"'\s;&|]+)`).FindAllStringSubmatch(g.cmd, -1)...)
	for _, m := range found {
		p := g.join(m[1])
		if !isFile(p) {
			continue
		}
		if raw, err := os.ReadFile(p); err == nil {
			out.Write(raw)
			out.WriteString("\n\n")
		}
	}
	return out.String()
}

// findings lints a text with the settings of the project. A project with no .vale.ini, or with
// settings that do not load, has no findings.
func (g *guard) findings(s string) []lint.Finding {
	dir := g.project()
	if !isFile(filepath.Join(dir, ".vale.ini")) {
		return nil
	}
	checkers, cfg, err := lint.Setup(dir, "")
	if err != nil {
		return nil
	}
	all, err := lint.Run(s, checkers...)
	if err != nil {
		return nil
	}
	var out []lint.Finding
	for _, f := range all {
		if !dropped(f) && (cfg == nil || !cfg.IsAdvisory(f)) {
			out = append(out, f)
		}
	}
	return out
}

// dropped mirrors tools/alex/filter.json of agent-standards. The script lint leaves these out.
func dropped(f lint.Finding) bool {
	return f.Checker == "lexi" && (f.Source == "retext-profanities" || oneOf(f.Rule, "just", "host-hostess", "hostesses-hosts", "obvious", "simple", "clearly", "easy"))
}

func (g *guard) checkMessage(what, msg string) string {
	if trailerRe.MatchString(msg) || trailerRe.MatchString(g.cmd) {
		return "The " + what + " carries an AI-attribution line (Co-Authored-By: Claude, Generated with Claude Code, or similar). The user's rules forbid it, and they override the platform default. Remove it."
	}
	if msg == "" {
		return ""
	}
	// A commit message gets the ASD-STE100 rules only. A grade score means nothing on one line.
	var lines []string
	for _, f := range g.findings(msg) {
		if f.Checker == "vale" && (strings.HasPrefix(f.Rule, "ASD-STE100.") || f.Rule == "Microsoft.Dashes") {
			lines = append(lines, "line "+f.String())
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "The " + what + " breaks ASD-STE100 (CLAUDE.md § Documentation style). Rewrite it, then run the command again:\n" + strings.Join(lines, "\n")
}

func (g *guard) commit() string {
	if !g.mentions("git") || !g.has(commitGit) {
		return ""
	}
	project := g.project()
	branch, ok := g.output(g.gitDir(), nil, "git", "symbolic-ref", "--quiet", "--short", "HEAD")
	if !ok {
		branch = ""
	}
	if branch == "main" || branch == "master" {
		return "This commit would land on " + branch + ". Work on a <type>/<short-description> branch: git switch -c feature/<desc> main. VCS.md § Branching."
	}
	script := filepath.Join(project, "scripts", "lint-branch-name.sh")
	if st, err := os.Stat(script); branch != "" && err == nil && st.Mode()&0o111 != 0 {
		if out, ok := g.output("", nil, script, branch); !ok {
			return out + "\nRename the branch first: vcs git branch rename <type>/<short-description>. It checks the new name, then renames. VCS.md § Branching."
		}
	}
	return g.checkMessage("commit message", g.message("-m|--message", "-F|--file"))
}

var (
	quotedRe = re(`"((?:[^"\\]|\\.)*)"|'([^']*)'`)
	draftRe  = re(`(?i)^\s*(?:WIP:|\[WIP\])\s*`)
	claimRe  = re(`^⏳ claim host=[A-Za-z0-9._:?-]+ session=[A-Za-z0-9._:?-]+ pid=[A-Za-z0-9._:?-]+ since=[A-Za-z0-9._:?-]+$`)
)

const scriptTrailer = "The Forgejo script text carries an AI-attribution line (Co-Authored-By: Claude, Generated with Claude Code, or similar). The user's rules forbid it, and they override the platform default. Remove it."

func (g *guard) lintScriptText(s, what string) string {
	if trailerRe.MatchString(s) {
		return scriptTrailer
	}
	found := g.findings(s)
	if len(found) == 0 {
		return ""
	}
	lines := make([]string, len(found))
	for i, f := range found {
		lines[i] = "line " + f.String()
	}
	return "The " + what + " of this Forgejo script call breaks the prose lint. The script would exit 65 and send nothing. Rewrite the " + what + ", then run the command again:\nIn the " + what + ":\n" + strings.Join(lines, "\n")
}

func (g *guard) tracker() string {
	if !g.mentions("tea", "gt", "fj", "forgejo", "vcs") {
		return ""
	}
	var c calls
	c.check(dropHeredocs(g.cmd))
	if c.what != "" {
		return "A direct `" + c.what + "` writes to the tracker without the prose lint that the Forgejo scripts force. Use " + c.use + " instead. It lints the text, then sends it. A read stays allowed. See docs/Topics/Forgejo-Scripts.md and docs/Topics/VCS.md § Direct tea and fj writes."
	}
	if c.lint {
		msg := g.message("-t|--title|-d|--description|-b|--body|-c|--comment", "-F|--body-file")
		for _, m := range quotedRe.FindAllStringSubmatch(g.cmd, -1) {
			msg += m[1] + m[2] + "\n\n"
		}
		if reason := g.checkMessage("Forgejo text", msg); reason != "" {
			return reason
		}
	}
	if len(c.texts) == 0 {
		return ""
	}
	// A body that the same command writes is not a file yet. The command text holds it.
	if trailerRe.MatchString(g.cmd) {
		return "The Forgejo script call carries an AI-attribution line (Co-Authored-By: Claude, Generated with Claude Code, or similar). The user's rules forbid it, and they override the platform default. Remove it."
	}
	for _, t := range c.texts {
		body, what := t.value+"\n", "title"
		switch t.kind {
		case "file", "cfile":
			if t.value == "" || t.value == "-" || strings.HasPrefix(t.value, "$") {
				continue
			}
			p := g.join(t.value)
			if !isFile(p) {
				continue
			}
			raw, err := os.ReadFile(p)
			if err != nil || (t.kind == "cfile" && claimRe.MatchString(strings.TrimSuffix(string(raw), "\n"))) {
				continue
			}
			body, what = string(raw), "body"
			if t.kind == "cfile" {
				what = "comment"
			}
		case "ptitle":
			// A leading draft marker is not prose.
			body = draftRe.ReplaceAllString(body, "")
		case "desc":
			what = "description"
		case "ibody":
			what = "body"
		}
		if reason := g.lintScriptText(body, what); reason != "" {
			return reason
		}
	}
	return ""
}
