package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/guard"
)

// gitVerb runs one of the checked git verbs. It takes the raw arguments, because git has flags
// that the other verbs reject. Each verb runs its checks, stops at the first failure, then runs git
// and returns the exit code of git.
func gitVerb(ctx context.Context, v Verb, args []string, env Env) int {
	if env.Exec == nil {
		fprintln(env.Stderr, "vcs: this build can't run git")
		return ExitUnavailable
	}
	g := gitRunner{ctx: ctx, env: env}
	if len(args) > 0 && args[0] == "-C" {
		if len(args) < 2 || args[1] == "" {
			return usage(env, v)
		}
		g.dir, args = args[1], args[2:]
	}
	switch v.Name {
	case "commit":
		return g.commit(args)
	case "push":
		return g.push(args)
	case "pull":
		return g.pull(v, args)
	case "merge":
		return g.merge(v, args)
	case "rebase":
		return g.rebase(v, args)
	case "branch":
		return g.branch(v, args)
	case "stash":
		return g.stash(v, args)
	}
	return usage(env, v)
}

type gitRunner struct {
	ctx context.Context
	env Env
	dir string // the -C directory. Empty means the current one
	// ran collects the stages of hk.pkl that vcs ran ahead of git.
	ran *[]string
}

// git puts -C <dir> in front of the arguments of a git call, when the verb got one.
func (g gitRunner) git(args []string) []string {
	if g.dir == "" {
		return args
	}
	return append([]string{"-C", g.dir}, args...)
}

// query runs git and returns the trimmed standard output and the exit code.
func (g gitRunner) query(args ...string) (string, int) {
	var out bytes.Buffer
	code := g.env.Exec(g.ctx, "git", g.git(args), &out, &bytes.Buffer{})
	return strings.TrimSpace(out.String()), code
}

// run runs git and shows its whole result.
func (g gitRunner) run(args ...string) int {
	code := g.env.Exec(g.ctx, "git", g.git(args), g.env.Stdout, g.env.Stderr)
	if code != 0 && len(args) > 0 {
		fprintf(g.env.Stderr, "vcs: git %s failed with exit %d. Read the output above before the next step.\n", args[0], code)
	}
	return code
}

func (g gitRunner) branchName() string {
	b, code := g.query("symbolic-ref", "--quiet", "--short", "HEAD")
	if code != 0 {
		return ""
	}
	return b
}

// remote reads the origin address without the network. It returns the host name and the owner/name path.
func (g gitRunner) remote() (host, repo string, ok bool) {
	url, code := g.query("remote", "get-url", "origin")
	if code != 0 {
		return "", "", false
	}
	h, r, err := forge.ParseRemote(url)
	return h, r, err == nil
}

// forgeKind names the forge as the scripts do: github for github.com, forgejo for any other host.
func forgeKind(host string) string {
	switch strings.ToLower(host) {
	case "github.com", "www.github.com":
		return "github"
	}
	return "forgejo"
}

// note prints which forge origin is, on stderr, before the git call. The scripts print it too.
func (g gitRunner) note() {
	if h, _, ok := g.remote(); ok {
		fprintf(g.env.Stderr, "vcs: host=%s\n", forgeKind(h))
	}
}

// defaultBranch finds the default branch of origin without the network. It reads origin/HEAD, tries
// main and master, then falls back to main.
func (g gitRunner) defaultBranch() string {
	if ref, code := g.query("symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); code == 0 && ref != "" {
		return strings.TrimPrefix(ref, "origin/")
	}
	for _, b := range []string{"main", "master"} {
		for _, ref := range []string{"refs/remotes/origin/" + b, "refs/heads/" + b} {
			if _, code := g.query("show-ref", "--verify", "--quiet", ref); code == 0 {
				return b
			}
		}
	}
	return "main"
}

// prHint says how to open the pull request for a branch that a push just sent.
func (g gitRunner) prHint(branch string) {
	h, repo, ok := g.remote()
	if !ok {
		return
	}
	base := g.defaultBranch()
	if branch == base {
		return
	}
	if forgeKind(h) == "github" {
		fprintf(g.env.Stdout, "vcs: host=github. Open the pull request: vcs pr create --head %s, or open https://%s/%s/compare/%s...%s?expand=1\n", branch, h, repo, base, branch)
		return
	}
	fprintf(g.env.Stdout, "vcs: host=forgejo. Open the pull request: vcs pr create <title> --body-file <file> --draft, or open https://%s/%s/compare/%s...%s\n", h, repo, base, branch)
}

func (g gitRunner) ok(check string) { fprintf(g.env.Stdout, "vcs: check %s: ok\n", check) }

func (g gitRunner) refuse(code int, format string, a ...any) int {
	fprintf(g.env.Stderr, "vcs: "+format+"\n", a...)
	return code
}

// bypass refuses a flag that skips the git hooks.
func (g gitRunner) bypass(args []string, shortN bool) int {
	for _, a := range args {
		if guard.Is(a, "--no-verify") {
			return g.refuse(ExitUsage, "--no-verify skips the git hooks, which run the same steps as CI. Drop the flag and run the command again. If a hook fails, read what it reports and fix that. To run one hook alone: git hook run pre-commit")
		}
		if shortN && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") {
			// The letters before m, F, C, c, or S can hold -n. A later letter starts a value.
			pre := a[1:]
			if i := strings.IndexAny(pre, "mFCcS"); i >= 0 {
				pre = pre[:i]
			}
			if strings.Contains(pre, "n") {
				return g.refuse(ExitUsage, "-n skips the git hooks, as --no-verify does. Drop the flag and run the command again. If a hook fails, read what it reports and fix that. To run one hook alone: git hook run pre-commit")
			}
		}
	}
	g.ok("no-hook-bypass")
	return -1
}

// notDefault refuses to write on the default branch.
func (g gitRunner) notDefault(what string) int {
	if b := g.branchName(); b == "main" || b == "master" {
		return g.refuse(ExitFail, "this %s would land on %s. Work on a <type>/<short-description> branch: vcs git branch create feature/<desc>", what, b)
	}
	g.ok("not-default-branch")
	return -1
}

// firstCommit tells whether the next commit is the first one, on main or master.
func (g gitRunner) firstCommit() bool {
	if b := g.branchName(); b != "main" && b != "master" {
		return false
	}
	_, code := g.query("rev-parse", "--verify", "--quiet", "HEAD")
	return code != 0
}

// branchOK checks the branch name against the type/short-description rule.
func (g gitRunner) branchOK() int {
	b := g.branchName()
	if b == "" {
		fprintln(g.env.Stdout, "vcs: check branch-name: skipped (detached head)")
		return -1
	}
	if r := g.guardBranch(b); len(r) > 0 {
		rename := g.renameCommand(b)
		g.env.setNext("run `" + rename + "`, then run the commit again. The rename is the fix, so do it now, with no question to the user")
		return g.refuse(ExitFail, "guard: %s. Rename it, then commit again: %s", r[0], rename)
	}
	return g.lintBranch(b)
}

// renameCommand is the command that gives the current branch a name the guard accepts. When origin
// holds the old name, --remote moves the branch there too. It reads the local ref only.
func (g gitRunner) renameCommand(b string) string {
	cmd := "vcs git branch rename "
	if _, code := g.query("show-ref", "--verify", "--quiet", "refs/remotes/origin/"+b); code == 0 {
		cmd += "--remote "
	}
	return cmd + guard.SuggestBranch(b)
}

// guardBranch checks a branch name. In a project with scripts/lint-branch-name.sh, the script can
// accept a name that the guard does not: a new type, or the branch of a bot. A name that reads as
// main or master stays refused. A name with the shape type/short-description passes here. Then
// lintBranch runs the script and shows what it says.
func (g gitRunner) guardBranch(b string) []string {
	r := guard.Branch(b)
	if len(r) == 0 || guard.Protected(b) {
		return r
	}
	s := g.branchScript()
	if s == "" {
		return r
	}
	if guard.Shaped(b) {
		return nil
	}
	// Another name passes only when the script accepts it, and it is not the default branch.
	var out bytes.Buffer
	if strings.EqualFold(b, g.defaultBranch()) || g.env.Exec(g.ctx, s, []string{b}, &out, &out) != 0 {
		return r
	}
	return nil
}

// branchScript is the path of the project's scripts/lint-branch-name.sh, or empty.
func (g gitRunner) branchScript() string {
	if g.env.Exec == nil {
		return ""
	}
	top, code := g.query("rev-parse", "--show-toplevel")
	if s := filepath.Join(top, "scripts", "lint-branch-name.sh"); code == 0 && isExec(s) {
		return s
	}
	return ""
}

// lintBranch runs the project's scripts/lint-branch-name.sh on a branch name, when the project has it.
func (g gitRunner) lintBranch(b string) int {
	if s := g.branchScript(); s != "" {
		var out bytes.Buffer
		if g.env.Exec(g.ctx, s, []string{b}, &out, &out) != 0 {
			fprint(g.env.Stderr, out.String())
			return g.refuse(ExitFail, "check branch-name failed in scripts/lint-branch-name.sh. Rename the branch")
		}
		g.ok("branch-name")
		return -1
	}
	g.ok("branch-name")
	return -1
}

// messageFile reads the file of -F or --file. It returns the text, and the path that git must
// read in its place.
type messageFile func(path string) (text, use string, err error)

// message finds the text of a commit message in the git arguments. It returns the arguments for
// git, with each file path as read gives it.
func message(args []string, read messageFile) (msg string, call []string, found bool, err error) {
	call = slices.Clone(args)
	var parts []string
	text := func(v string) string {
		parts = append(parts, v)
		found = true
		return v
	}
	file := func(path string) string {
		body, use, e := read(path)
		if e != nil {
			err = errors.Join(err, e)
			return path
		}
		text(body)
		return use
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func(use func(string) string) {
			if i+1 < len(args) {
				i++
				call[i] = use(args[i])
			}
		}
		long := func(full string, use func(string) string) bool {
			v, has, ok := guard.Long(a, full)
			switch {
			case !ok:
				return false
			case has:
				call[i] = strings.TrimSuffix(a, v) + use(v)
			default:
				next(use)
			}
			return true
		}
		switch {
		case a == "--":
			// Each argument after this one is a path.
			return strings.Join(parts, "\n\n"), call, found, err
		case long("--message", text), long("--file", file):
		case len(a) > 1 && a[0] == '-' && a[1] != '-':
			// Git joins short flags, as in -am. The value of m or F is the rest, else the next argument.
		letters:
			for j := 1; j < len(a); j++ {
				var use func(string) string
				switch a[j] {
				case 'm':
					use = text
				case 'F':
					use = file
				case 'c', 'C', 't', 'S', 'u', 'X':
					// The rest is the value of this flag.
					break letters
				default:
					continue
				}
				if j+1 < len(a) {
					call[i] = a[:j+1] + use(a[j+1:])
				} else {
					next(use)
				}
				break
			}
		}
	}
	return strings.Join(parts, "\n\n"), call, found, err
}

// messageFiles reads the message files of one git call. Git cannot read standard input a second
// time, so a message from there goes to a temporary file. done removes that file.
func (g gitRunner) messageFiles() (read messageFile, done func()) {
	temp := ""
	var stdin []byte
	read = func(path string) (string, string, error) {
		if path == "-" {
			if temp == "" {
				var err error
				if g.env.Stdin != nil {
					if stdin, err = io.ReadAll(g.env.Stdin); err != nil {
						return "", "", err
					}
				}
				f, err := os.CreateTemp("", "vcs-message-*")
				if err != nil {
					return "", "", err
				}
				temp = f.Name()
				_, err = f.Write(stdin)
				if err = errors.Join(err, f.Close()); err != nil {
					return "", "", err
				}
			}
			return string(stdin), temp, nil
		}
		// Git reads a relative path from the folder of -C.
		full := path
		if !filepath.IsAbs(full) {
			full = filepath.Join(g.dir, full)
		}
		body, err := os.ReadFile(full)
		return string(body), path, err
	}
	return read, func() {
		if temp != "" {
			_ = os.Remove(temp)
		}
	}
}

// trailers gives each --trailer value as git writes it into the message.
func trailers(args []string) string {
	var out []string
	for i := 0; i < len(args); i++ {
		v, has, ok := guard.Long(args[i], "--trailer")
		if !ok || (!has && i+1 >= len(args)) {
			continue
		}
		if !has {
			i++
			v = args[i]
		}
		// Git also takes = between the key and the value, and writes a colon.
		if eq := strings.Index(v, "="); eq >= 0 && !strings.Contains(v[:eq], ":") {
			v = v[:eq] + ": " + v[eq+1:]
		}
		out = append(out, v)
	}
	return strings.Join(out, "\n")
}

// text checks a message for an AI credit line, then runs the prose lint.
func (g gitRunner) text(msg, what string) int {
	if r := guard.Credit(msg); len(r) > 0 {
		return g.refuse(ExitLint, "guard: %s. Delete that line from the %s, then run the command again", r[0], what)
	}
	g.ok("attribution")
	if code := lintText(g.env, msg); code != ExitOK {
		fprintf(g.env.Stderr, "vcs: Rewrite the %s with the fixes above, then run the command again.\n", what)
		return code
	}
	g.ok("prose")
	return -1
}

// wiringScript finds the wiring check the scripts use. A project holds it in its agent-standards
// submodule. The agent-standards checkout holds it in hooks/.
func wiringScript(top string) string {
	if s := filepath.Join(top, ".claude", "agent-standards", "hooks", "check-wiring.sh"); isFile(s) {
		return s
	}
	if _, err := os.Lstat(filepath.Join(top, ".claude", "agent-standards")); err != nil &&
		isFile(filepath.Join(top, "bin", "install.sh")) {
		if s := filepath.Join(top, "hooks", "check-wiring.sh"); isFile(s) {
			return s
		}
	}
	return ""
}

// wiring runs the wiring check, as vcs-lib.sh does. It returns 0 when it passes or the check is off
// or absent, and 1 when it fails. The output of a failure goes to stderr. AGENT_STANDARDS_WIRING_GUARD=off
// skips the check on purpose.
func (g gitRunner) wiring(top string, quiet bool) int {
	skip := func(why string) int {
		if !quiet {
			fprintf(g.env.Stdout, "vcs: check wiring: skipped (%s)\n", why)
		}
		return 0
	}
	if g.env.Getenv != nil && g.env.Getenv("AGENT_STANDARDS_WIRING_GUARD") == "off" {
		return skip("AGENT_STANDARDS_WIRING_GUARD=off")
	}
	s := wiringScript(top)
	if s == "" {
		return skip("no check-wiring.sh")
	}
	var out bytes.Buffer
	if g.env.Exec(g.ctx, "env", []string{"CLAUDE_PROJECT_DIR=" + top, "bash", s, "--ci"}, &out, &out) != 0 {
		fprint(g.env.Stderr, out.String())
		return 1
	}
	return 0
}

// wiringNotes says how to repair the wiring and how to run the check alone. It prints them when a
// wiring check fails and stops a verb.
func (g gitRunner) wiringNotes(top string) {
	s := wiringScript(top)
	if s == "" {
		return
	}
	rel := func(p string) string {
		if r, err := filepath.Rel(top, p); err == nil {
			return r
		}
		return p
	}
	install := filepath.Join(filepath.Dir(filepath.Dir(s)), "bin", "install.sh")
	fprintf(g.env.Stderr, "vcs: To repair the wiring, run from %s: %s\n", top, rel(install))
	fprintf(g.env.Stderr, "vcs: Read what the installer changed, then commit .claude/ with any submodule bump. To run only this check: %s --ci\n", rel(s))
}

func (g gitRunner) wiringOff() bool {
	return g.env.Getenv != nil && g.env.Getenv("AGENT_STANDARDS_WIRING_GUARD") == "off"
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// project runs the project's own check scripts, when the project has them.
func (g gitRunner) project(verb string) int {
	top, code := g.query("rev-parse", "--show-toplevel")
	if code != 0 {
		return -1
	}
	if g.wiring(top, false) != 0 {
		g.wiringNotes(top)
		return g.refuse(ExitFail, "check wiring failed in %s. Fix each line above, or run the installer, then run the command again", top)
	}
	if wiringScript(top) != "" && !g.wiringOff() {
		g.ok("wiring")
	}
	return g.projectScript(top, code, verb)
}

// projectScript runs scripts/vcs-checks.sh <verb>, when the project has it.
func (g gitRunner) projectScript(top string, code int, verb string) int {
	if code != 0 {
		return -1
	}
	if s := filepath.Join(top, "scripts", "vcs-checks.sh"); isExec(s) {
		if g.env.Exec(g.ctx, s, []string{verb}, g.env.Stdout, g.env.Stderr) != 0 {
			fprintf(g.env.Stderr, "vcs: To run only this check, from %s: ./scripts/vcs-checks.sh %s\n", top, verb)
			return g.refuse(ExitFail, "check project (%s) failed. Fix what the lines above report, run the check alone until it passes, then run the command again", verb)
		}
		g.ok("project")
	} else {
		fprintln(g.env.Stdout, "vcs: check project: skipped (no scripts/vcs-checks.sh)")
	}
	return -1
}

func isExec(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

func (g gitRunner) commit(args []string) int {
	if c := g.bypass(args, true); c >= 0 {
		return c
	}
	// The first commit of a repository has no other place to go, because a branch needs a commit
	// to start from.
	if g.firstCommit() {
		fprintln(g.env.Stdout, "vcs: check not-default-branch: skipped (the first commit)")
	} else {
		if c := g.notDefault("commit"); c >= 0 {
			return c
		}
		if c := g.branchOK(); c >= 0 {
			return c
		}
	}
	g.doctor()
	if r := guard.Credit(trailers(args)); len(r) > 0 {
		return g.refuse(ExitLint, "guard: %s. Delete that --trailer, then run the command again", r[0])
	}
	read, done := g.messageFiles()
	defer done()
	msg, args, found, err := message(args, read)
	if err != nil {
		return g.refuse(ExitFail, "vcs cannot read the commit message, so it cannot check it. %v", err)
	}
	if found {
		if c := g.text(msg, "commit message"); c >= 0 {
			return c
		}
	} else {
		fprintln(g.env.Stdout, "vcs: check attribution: skipped (no message in the arguments)")
		fprintln(g.env.Stdout, "vcs: check prose: skipped (no message in the arguments)")
	}
	if c := g.stagedMarkdown(); c >= 0 {
		return c
	}
	if c := g.project("commit"); c >= 0 {
		return c
	}
	call := []string{"commit"}
	var top, head string
	var later bool
	if t, code := g.query("rev-parse", "--show-toplevel"); code == 0 && t != "" {
		top = t
		g.ran = &[]string{}
		skip, after, c := g.commitHooks(top, args, msg, found)
		if c >= 0 {
			return c
		}
		if skip {
			call = append(call, noVerify)
		}
		if later = after; later {
			head, _ = g.query("rev-parse", "--verify", "--quiet", "HEAD")
		}
	}
	g.note()
	restore := g.skipInHK()
	code := g.run(append(call, args...)...)
	restore()
	if code != 0 || !later {
		return code
	}
	return g.checkNewMessage(top, head)
}

// stagedMarkdown lints the Markdown of the index with Vale. It reads the staged content, not the
// working tree. A finding gives exit 65, and so does a Vale that cannot start or run, because a
// file that Vale never saw must not pass. A repo with no .vale.ini, or an index with no
// Markdown, passes with a note. It returns -1 when the commit may go on.
func (g gitRunner) stagedMarkdown() int {
	const check = "check staged-markdown: skipped"
	top, code := g.query("rev-parse", "--show-toplevel")
	if code != 0 {
		return -1
	}
	ini := filepath.Join(top, ".vale.ini")
	if !isFile(ini) {
		fprintf(g.env.Stdout, "vcs: %s (no .vale.ini)\n", check)
		return -1
	}
	list, code := g.query("diff", "--cached", "--name-only", "--diff-filter=ACM", "-z", "--", "*.md")
	if code != 0 {
		return g.refuse(ExitLint, "check staged-markdown: git could not list the staged files (exit %d). Run git diff --cached and fix what it reports", code)
	}
	var files []string
	for _, f := range strings.Split(list, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		fprintf(g.env.Stdout, "vcs: %s (no staged Markdown)\n", check)
		return -1
	}
	if g.env.NewVale == nil {
		fprintf(g.env.Stdout, "vcs: %s (this build has no Vale)\n", check)
		return -1
	}
	v, err := g.env.NewVale(ini)
	if err != nil {
		return g.refuse(ExitLint, "check staged-markdown: Vale cannot start: %v. Fix the .vale.ini, then run the command again", err)
	}
	bad := 0
	for _, f := range files {
		var body bytes.Buffer
		if c := g.env.Exec(g.ctx, "git", g.git([]string{"show", ":" + f}), &body, &bytes.Buffer{}); c != 0 {
			return g.refuse(ExitLint, "check staged-markdown: git could not read %s from the index (exit %d)", f, c)
		}
		fs, err := v.CheckAs(filepath.Join(top, f), body.String())
		if err != nil {
			return g.refuse(ExitLint, "check staged-markdown: Vale failed on %s: %v", f, err)
		}
		for _, x := range fs {
			if g.env.Advisory != nil && g.env.Advisory(x) {
				fprintf(g.env.Stderr, "vcs: lint: advisory: %s:%d:%d: %s (%s)\n", f, x.Line, x.Column, x.Message, x.Rule)
				continue
			}
			fprintf(g.env.Stderr, "vcs: lint: %s:%d:%d: %s (%s)\n", f, x.Line, x.Column, x.Message, x.Rule)
			bad++
		}
	}
	if bad > 0 {
		fprintln(g.env.Stderr, ruleSourceNote)
		return g.refuse(ExitLint, "check staged-markdown: %d finding(s) in the staged Markdown. Fix each one, stage the file again, then run the command again", bad)
	}
	fprintf(g.env.Stdout, "vcs: check staged-markdown: ok (%d file(s))\n", len(files))
	return -1
}

func (g gitRunner) push(args []string) int {
	for _, a := range args {
		short := strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a[1:], "f")
		if short || guard.Is(a, "--force-if-includes") {
			return g.refuse(ExitUsage, "force-push is off the table. Update the pull request with new commits on top. To fix a conflict, merge origin/main and push")
		}
	}
	if r := guard.Push(args); len(r) > 0 {
		return g.refuse(ExitUsage, "guard: %s. Update the pull request with new commits on top", r[0])
	}
	g.ok("no-force")
	if c := g.project("push"); c >= 0 {
		return c
	}
	if len(args) == 0 {
		if b := g.branchName(); b != "" {
			up, code := g.query("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
			// A branch cut from origin/main tracks origin/main, and a plain push then refuses.
			if code != 0 || up == "" || up[strings.Index(up+"/", "/")+1:] != b {
				args = []string{"-u", "origin", b}
			}
		}
	}
	call := []string{"push"}
	if top, code := g.query("rev-parse", "--show-toplevel"); code == 0 && top != "" {
		g.ran = &[]string{}
		skip, c := g.pushHooks(top, args)
		if c >= 0 {
			return c
		}
		if skip {
			call = append(call, noVerify)
		}
	}
	g.note()
	restore := g.skipInHK()
	code := g.run(append(call, args...)...)
	restore()
	if code == 0 {
		if b := g.branchName(); b != "" {
			g.prHint(b)
		}
		g.watchHint(args)
	}
	return code
}

func (g gitRunner) merge(v Verb, args []string) int {
	if len(args) == 0 {
		return usage(g.env, v)
	}
	if c := g.bypass(args, false); c >= 0 {
		return c
	}
	control, cont := false, false
	for _, a := range args {
		switch a {
		case "--abort", "--quit":
			control = true
		case "--continue":
			control, cont = true, true
		}
	}
	top, topCode := g.query("rev-parse", "--show-toplevel")
	heal := false
	switch {
	case !control:
		if c := g.notDefault("merge"); c >= 0 {
			return c
		}
		read, done := g.messageFiles()
		defer done()
		msg, call, found, err := message(args, read)
		if err != nil {
			return g.refuse(ExitFail, "vcs cannot read the merge message, so it cannot check it. %v", err)
		}
		args = call
		if found {
			if c := g.text(msg, "merge message"); c >= 0 {
				return c
			}
		}
		if topCode == 0 && g.wiring(top, false) != 0 {
			// The wiring can fail only because the branch lacks what main gained. The merge can be the
			// fix. So with a clean tree and no merge in progress, try the merge, then check again.
			dirty, _ := g.query("status", "--porcelain", "--untracked-files=no")
			_, inMerge := g.query("rev-parse", "--verify", "--quiet", "MERGE_HEAD")
			if dirty != "" || inMerge == 0 {
				return g.refuse(ExitFail, "check wiring failed, and the tree has changes or a merge in progress, so vcs can't try the merge. Commit or set the changes aside first")
			}
			fprintln(g.env.Stderr, "vcs: check wiring failed before the merge. vcs runs the merge, then checks the wiring on the result")
			heal = true
		} else if topCode == 0 && wiringScript(top) != "" && !g.wiringOff() {
			g.ok("wiring")
		}
		if c := g.projectScript(top, topCode, "merge"); c >= 0 {
			return c
		}
	case cont:
		if topCode == 0 && g.wiring(top, true) != 0 {
			g.wiringNotes(top)
			return g.refuse(ExitFail, "check wiring failed in %s. Fix each line above, or run the installer, then run the command again", top)
		}
	}
	before, _ := g.query("rev-parse", "--verify", "--quiet", "HEAD")
	g.note()
	code := g.run(append([]string{"merge"}, args...)...)
	if heal && code == 0 {
		if g.wiring(top, true) != 0 {
			if before != "" {
				g.run("reset", "-q", "--hard", before)
			}
			return g.refuse(ExitFail, "check wiring still fails after the merge. vcs put the branch back. The merge doesn't fix the wiring")
		}
		g.ok("wiring (after the merge)")
	}
	return code
}

func (g gitRunner) rebase(v Verb, args []string) int {
	if len(args) == 0 {
		return usage(g.env, v)
	}
	if c := g.bypass(args, false); c >= 0 {
		return c
	}
	control := false
	for _, a := range args {
		switch a {
		case "--abort", "--continue", "--skip", "--quit":
			control = true
		}
		// The letters before s, X, C, or S are flags. A later letter starts a value.
		short := ""
		if len(a) > 1 && a[0] == '-' && a[1] != '-' {
			short = a[1:]
			if i := strings.IndexAny(short, "sXCS"); i >= 0 {
				short = short[:i]
			}
		}
		if strings.Contains(short, "x") || guard.Is(a, "--exec") {
			return g.refuse(ExitUsage, "a rebase cannot run a command. Drop -x or --exec, and run the command yourself")
		}
		if strings.Contains(short, "i") || guard.Is(a, "--interactive") {
			return g.refuse(ExitUsage, "nobody answers an editor, so a rebase cannot be interactive")
		}
	}
	if !control {
		if c := g.notDefault("rebase"); c >= 0 {
			return c
		}
		if b := g.branchName(); b != "" {
			// Read the local origin ref, as the script does. The check needs no network.
			if _, code := g.query("show-ref", "--verify", "--quiet", "refs/remotes/origin/"+b); code == 0 {
				return g.refuse(ExitFail, "origin already holds %s, and a rebase needs a force-push. Merge instead: vcs git merge origin/%s", b, g.defaultBranch())
			}
		}
		g.ok("not-published")
		if c := g.project("rebase"); c >= 0 {
			return c
		}
	}
	g.note()
	return g.run(append([]string{"rebase"}, args...)...)
}

func (g gitRunner) branch(v Verb, args []string) int {
	if len(args) == 0 {
		return usage(g.env, v)
	}
	act, rest := args[0], args[1:]
	var names []string
	var remote, force bool
	for _, a := range rest {
		switch a {
		case "--remote":
			remote = true
		case "--force":
			force = true
		default:
			names = append(names, a)
		}
	}
	switch act {
	case "create":
		if len(names) < 1 || len(names) > 2 || force || remote || strings.HasPrefix(names[0], "-") {
			return usage(g.env, v)
		}
		if r := g.guardBranch(names[0]); len(r) > 0 {
			return g.refuse(ExitFail, "guard: %s", r[0])
		}
		if c := g.lintBranch(names[0]); c >= 0 {
			return c
		}
		var start string
		if len(names) == 2 {
			start = names[1]
		} else {
			d := g.defaultBranch()
			if _, code := g.query("show-ref", "--verify", "--quiet", "refs/remotes/origin/"+d); code == 0 {
				start = "origin/" + d
			} else if _, code := g.query("rev-parse", "--verify", "--quiet", "HEAD"); code == 0 {
				start = "HEAD"
			}
		}
		g.note()
		sw := []string{"switch", "--no-track", "-c", names[0]}
		// A repository with no commit has no start point. git then moves the unborn branch and
		// keeps the staged files.
		if start != "" {
			sw = append(sw, start)
		}
		return g.run(sw...)
	case "switch":
		if len(names) != 1 || force || remote || strings.HasPrefix(names[0], "-") {
			return usage(g.env, v)
		}
		g.note()
		return g.run("switch", names[0])
	case "list":
		if len(names) != 0 || force || remote {
			return usage(g.env, v)
		}
		return g.run("branch", "-vv")
	case "rename":
		if force || len(names) < 1 || len(names) > 2 || strings.HasPrefix(names[len(names)-1], "-") {
			return usage(g.env, v)
		}
		next := names[len(names)-1]
		old := g.branchName()
		if len(names) == 2 {
			old = names[0]
		}
		if old == "" {
			return g.refuse(ExitFail, "detached head: name the branch to rename")
		}
		d := g.defaultBranch()
		for _, n := range []string{old, next} {
			if n == d || n == "main" || n == "master" {
				return g.refuse(ExitFail, "refusing to rename to or from the default branch %s", n)
			}
		}
		if _, code := g.query("show-ref", "--verify", "--quiet", "refs/heads/"+old); code != 0 {
			return g.refuse(ExitFail, "no local branch %s", old)
		}
		if r := g.guardBranch(next); len(r) > 0 {
			return g.refuse(ExitFail, "guard: %s", r[0])
		}
		if c := g.lintBranch(next); c >= 0 {
			return c
		}
		if remote {
			return g.renameRemote(old, next)
		}
		return g.run("branch", "-m", old, next)
	case "delete":
		if len(names) != 1 || strings.HasPrefix(names[0], "-") {
			return usage(g.env, v)
		}
		n := names[0]
		if n == "main" || n == "master" || n == g.branchName() {
			return g.refuse(ExitFail, "never delete the default branch or the branch you are on")
		}
		flag := "-d"
		if force {
			flag = "-D"
		}
		if c := g.run("branch", flag, n); c != 0 {
			return c
		}
		if remote {
			return g.run("push", "origin", "--delete", n)
		}
		return ExitOK
	}
	return usage(g.env, v)
}

// renameRemote renames a branch on the server, then locally. The server call moves the head of
// each open pull request, so the pull request keeps its number. A branch that origin doesn't hold
// gets no server call: the new name is pushed instead. The driver check runs before any change.
func (g gitRunner) renameRemote(old, next string) int {
	held := g.originHolds(old)
	if !held || g.forgeOf() != "forgejo" {
		// No server rename: push the new name first, so the commits are never off the remote. Then
		// drop the old name.
		if c := g.run("branch", "-m", old, next); c != ExitOK {
			return c
		}
		if c := g.run("push", "-u", "origin", next); c != ExitOK {
			return c
		}
		if held {
			if c := g.run("push", "origin", "--delete", old); c != ExitOK {
				return c
			}
			fprintf(g.env.Stderr, "vcs: origin no longer has %s. A pull request that used %s as its head is closed. Open one for %s with vcs pr create.\n", old, old, next)
		}
		return ExitOK
	}
	if g.env.RemoteURL == nil || g.env.NewClient == nil {
		fprintln(g.env.Stderr, "vcs: this build can't reach a forge")
		return ExitUnavailable
	}
	url, err := g.env.RemoteURL()
	if err != nil {
		fprintf(g.env.Stderr, "vcs: no home remote. %v\n", err)
		return ExitFail
	}
	host, repo, err := forge.ParseRemote(url)
	if err != nil {
		fprintf(g.env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	c, err := g.env.NewClient(host, repo)
	if err != nil {
		fprintf(g.env.Stderr, "vcs: %s: %v\n", host, err)
		if errors.Is(err, forge.ErrUnsupported) {
			return ExitUnavailable
		}
		return ExitFail
	}
	r, ok := c.(forge.BranchRenamer)
	if !ok {
		fprintf(g.env.Stderr, "vcs: the driver for %s can't rename a branch on the server\n", host)
		return ExitUnavailable
	}
	if err := r.BranchRename(g.ctx, old, next); err != nil {
		fprintf(g.env.Stderr, "vcs: the host refused to rename %s on origin. Nothing changed locally. %v\n", old, err)
		return ExitFail
	}
	fprintf(g.env.Stderr, "vcs: origin renamed %s to %s. An open pull request keeps its number.\n", old, next)
	if c := g.run("branch", "-m", old, next); c != ExitOK {
		return c
	}
	if c := g.run("fetch", "origin"); c != ExitOK {
		fprintf(g.env.Stderr, "vcs: origin renamed. Run git fetch origin, then git branch --set-upstream-to=origin/%s %s\n", next, next)
		return ExitOK
	}
	return g.run("branch", "--set-upstream-to=origin/"+next, next)
}

// originHolds says whether origin has a branch. It reads the local ref, then asks the server.
func (g gitRunner) originHolds(b string) bool {
	if _, code := g.query("show-ref", "--verify", "--quiet", "refs/remotes/origin/"+b); code == 0 {
		return true
	}
	_, code := g.query("ls-remote", "--exit-code", "--heads", "origin", b)
	return code == 0
}

// forgeOf names the forge of origin. With no origin it reads the home remote of the build.
func (g gitRunner) forgeOf() string {
	if h, _, ok := g.remote(); ok {
		return forgeKind(h)
	}
	if g.env.RemoteURL != nil {
		if url, err := g.env.RemoteURL(); err == nil {
			if h, _, err := forge.ParseRemote(url); err == nil {
				return forgeKind(h)
			}
		}
	}
	return "forgejo"
}

// stashRef matches a stash named by position, as git prints it. A bare stash, a sha, or a branch
// name is not a stash reference, so a destructive verb never guesses which stash to touch.
var stashRef = regexp.MustCompile(`^stash@\{[0-9]+\}$`)

// stash runs the checked stash verbs: push, list, show, apply, drop, pop. Apply, drop, and pop take
// one explicit stash@{n}. Drop and pop print the stash before they act. There is no clear.
func (g gitRunner) stash(v Verb, args []string) int {
	if len(args) == 0 {
		return usage(g.env, v)
	}
	act, rest := args[0], args[1:]
	switch act {
	case "push":
		var msg string
		var haveMsg, untracked bool
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "-m", "--message":
				if i+1 >= len(rest) || haveMsg {
					return usage(g.env, v)
				}
				msg, haveMsg = rest[i+1], true
				i++
			case "-u", "--include-untracked":
				untracked = true
			default:
				return usage(g.env, v)
			}
		}
		if !haveMsg || strings.TrimSpace(msg) == "" {
			return usage(g.env, v)
		}
		if r := guard.Credit(msg); len(r) > 0 {
			return g.refuse(ExitLint, "guard: %s. Delete that line from the stash message, then run the command again", r[0])
		}
		call := []string{"stash", "push"}
		if untracked {
			call = append(call, "--include-untracked")
		}
		return g.run(append(call, "-m", msg)...)
	case "list":
		if len(rest) != 0 {
			return usage(g.env, v)
		}
		return g.run("stash", "list")
	case "show":
		ref := "stash@{0}"
		switch {
		case len(rest) == 1 && stashRef.MatchString(rest[0]):
			ref = rest[0]
		case len(rest) != 0:
			return usage(g.env, v)
		}
		return g.run("stash", "show", "--patch", ref)
	case "apply", "drop", "pop":
		if len(rest) != 1 || !stashRef.MatchString(rest[0]) {
			return usage(g.env, v)
		}
		ref := rest[0]
		line, ok := g.stashLine(ref)
		if !ok {
			return g.refuse(ExitFail, "no stash %s. List them with: vcs git stash list", ref)
		}
		if act != "apply" {
			fprintf(g.env.Stdout, "vcs: stash %s: %s\n", ref, line)
			if act == "drop" {
				fprintln(g.env.Stdout, "vcs: this drops the stash. Recover it from the sha above with: git stash store -m <message> <sha>")
			}
		}
		return g.run("stash", act, ref)
	case "clear":
		return g.refuse(ExitUsage, "vcs git stash never offers clear, because it drops every stash at once. Drop one stash by name: vcs git stash drop stash@{<n>}")
	}
	return usage(g.env, v)
}

// stashLine describes one stash as "<subject> (sha <sha>)". It reads the stash list.
func (g gitRunner) stashLine(ref string) (string, bool) {
	out, code := g.query("stash", "list", "--format=%gd%x09%H%x09%gs")
	if code != 0 {
		return "", false
	}
	for _, l := range strings.Split(out, "\n") {
		f := strings.SplitN(l, "\t", 3)
		if len(f) == 3 && f[0] == ref {
			return f[2] + " (sha " + f[1] + ")", true
		}
	}
	return "", false
}
