package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/hooks"
)

const (
	preCommit = "pre-commit"
	commitMsg = "commit-msg"
	// noVerify is the git flag that skips the commit hooks. Only commitHooks decides to send it.
	noVerify = "--no-verify"
)

// commitHooks runs the pre-commit and commit-msg stages that hk.pkl declares, before git commit.
// skip says that git must skip its own hooks, so that each stage runs once. later says that
// commit-msg must run on the message of the new commit, because no run can read it before. It
// gives a negative code to continue.
func (g gitRunner) commitHooks(top string, args []string, msg string, hasMsg bool) (skip, later bool, code int) {
	if noHK(top) {
		scope := hooks.ResolveScope(g.ctx, top, preCommit)
		if staged, _ := commitShape(args); !staged {
			scope = hooks.WorktreeScope(g.ctx, top)
		}
		return false, false, g.common(top, preCommit, scope)
	}
	declared, code := g.declared(top, preCommit, commitMsg)
	if code >= 0 || len(declared) == 0 {
		return false, false, code
	}
	staged, final := commitShape(args)
	final = final && hasMsg
	mine, other := g.installedHooks(preCommit, commitMsg)
	// The skip flag drops every commit hook of git. Pass it only when the run here covers each one.
	skip = staged && final
	for _, stage := range []string{preCommit, commitMsg} {
		if other[stage] || (mine[stage] && !slices.Contains(declared, stage)) {
			skip = false
		}
	}

	before, _ := g.query("write-tree")
	for _, stage := range declared {
		switch {
		case !skip && mine[stage]:
			fprintf(g.env.Stdout, "vcs: check %s: the git hook runs it\n", stage)
		case stage == commitMsg && !final:
			// An installed hook of another kind reads the message itself. With none, run after git.
			later = !other[stage]
			fprintf(g.env.Stdout, "vcs: check %s: not before git (the message is not final yet)\n", stage)
		default:
			if code := g.stage(top, stage, msg, !staged); code != -1 {
				return false, false, code
			}
		}
	}

	// A step can change the index. Git must commit the tree that passed.
	ranPre := slices.Contains(declared, preCommit) && (skip || !mine[preCommit])
	if after, _ := g.query("write-tree"); ranPre && after != before {
		fprintln(g.env.Stderr, "vcs: the staged tree changed during the run. Run pre-commit again.")
		if code := g.stage(top, preCommit, msg, !staged); code != -1 {
			return false, false, code
		}
		if again, _ := g.query("write-tree"); again != after {
			return false, false, g.refuse(ExitFail, "the staged tree changed again. A step of pre-commit rewrites files. Make it check only")
		}
	}
	return skip, later, -1
}

// checkNewMessage runs commit-msg on the message of the commit that git just made. before is the
// head from ahead of the call. It returns the exit code of the whole verb.
func (g gitRunner) checkNewMessage(top, before string) int {
	if head, code := g.query("rev-parse", "--verify", "--quiet", "HEAD"); code != 0 || head == before {
		return ExitOK
	}
	msg, code := g.query("log", "-1", "--format=%B")
	if code != 0 {
		return g.refuse(ExitFail, "git made the commit, but vcs cannot read its message")
	}
	if code := g.stage(top, commitMsg, msg, false); code >= 0 {
		fprintln(g.env.Stderr, "vcs: git already made the commit. Correct the message: vcs git commit --amend")
		return code
	}
	return ExitOK
}

// declared lists which of the stages hk.pkl declares. It gives a negative code to continue.
func (g gitRunner) declared(top string, stages ...string) ([]string, int) {
	h, err := hooks.LoadHK(g.ctx, top, stages...)
	if err != nil {
		code := ExitFail
		if errors.Is(err, hooks.ErrNotRun) {
			code = ExitUnavailable
		}
		return nil, g.refuse(code, "%v", err)
	}
	var names []string
	if h != nil {
		for _, k := range h.Hooks {
			names = append(names, k.Name)
		}
	}
	return names, -1
}

// skipInHK tells hk to skip the stages that vcs ran. A script of git can reach hk by a path that
// vcs cannot read, and that stage must not run again. The result restores the variable.
func (g gitRunner) skipInHK() (restore func()) {
	const name = "HK_SKIP_HOOK"
	if g.ran == nil || len(*g.ran) == 0 {
		return func() {}
	}
	old, had := os.LookupEnv(name)
	value := strings.Join(*g.ran, ",")
	if old != "" {
		value = old + "," + value
	}
	_ = os.Setenv(name, value)
	return func() {
		if had {
			_ = os.Setenv(name, old)
			return
		}
		_ = os.Unsetenv(name)
	}
}

// stage runs one stage and prints its steps. It gives a negative code when every step passed or skipped.
func (g gitRunner) stage(top, stage, msg string, all bool) int {
	req := hooks.StageRequest{Root: top, Stage: stage, All: all}
	if stage == commitMsg {
		f, err := os.CreateTemp("", "vcs-commit-msg-*")
		if err != nil {
			return g.refuse(ExitFail, "%v", err)
		}
		defer func() { _ = os.Remove(f.Name()) }()
		_, err = f.WriteString(msg + "\n")
		if err = errors.Join(err, f.Close()); err != nil {
			return g.refuse(ExitFail, "%v", err)
		}
		req.MessageFile = f.Name()
	}
	rep, err := hooks.RunStage(g.ctx, req)
	if err != nil {
		return g.refuse(ExitUnavailable, "%v", err)
	}
	printReport(g.env, rep)
	if g.ran != nil && !slices.Contains(*g.ran, stage) {
		*g.ran = append(*g.ran, stage)
	}
	if code := reportCode(rep); code != ExitOK {
		return g.refuse(code, "%s did not pass. Read the output above", stage)
	}
	return -1
}

// commitShape reads the arguments of git commit. staged says that the commit takes the index as it
// is. final says that a message from the arguments reaches the commit unchanged. An unknown
// argument gives false for both.
func commitShape(args []string) (staged, final bool) {
	plain := []string{"-s", "--signoff", "-q", "--quiet", "-v", "--verbose", "--amend", "--no-edit", "--allow-empty", "--allow-empty-message"}
	staged, final = true, true
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, joined := strings.Cut(a, "=")
		switch {
		case name == "-m" || name == "--message" || name == "-F" || name == "--file" || name == "--author" || name == "--date":
			if !joined {
				i++
			}
		case strings.HasPrefix(a, "-m") || strings.HasPrefix(a, "-S") || slices.Contains(plain, a):
		case a == "-a" || a == "--all":
			// Git stages the changed files itself, so the index is not the commit yet.
			staged = false
		case a == "-e" || a == "--edit":
			final = false
		case name == "--trailer":
			if !joined {
				i++
			}
			final = false
		default:
			return false, false
		}
	}
	return staged, final
}

// installedHooks finds the commit hooks that git would run. The first result holds the stages whose hook calls
// hk. The second holds the stages with any other hook.
func (g gitRunner) installedHooks(stages ...string) (mine, other map[string]bool) {
	mine, other = map[string]bool{}, map[string]bool{}
	add := func(stage, command string) {
		if strings.Contains(command, "hk run "+stage) {
			mine[stage] = true
		} else {
			other[stage] = true
		}
	}
	if dir, code := g.query("rev-parse", "--path-format=absolute", "--git-path", "hooks"); code == 0 && dir != "" {
		for _, stage := range stages {
			path := filepath.Join(dir, stage)
			if b, err := os.ReadFile(path); err == nil && isExec(path) {
				add(stage, string(b))
			}
		}
	}
	// Git can also take a hook from its configuration: hook.<name>.command and hook.<name>.event.
	out, code := g.query("config", "--get-regexp", `^hook\.`)
	if code != 0 {
		return mine, other
	}
	commands, events := map[string]string{}, map[string][]string{}
	for _, line := range strings.Split(out, "\n") {
		key, value, _ := strings.Cut(line, " ")
		if name, ok := strings.CutSuffix(key, ".command"); ok {
			commands[name] = value
		} else if name, ok := strings.CutSuffix(key, ".event"); ok {
			events[name] = append(events[name], value)
		}
	}
	for name, list := range events {
		for _, stage := range list {
			if slices.Contains(stages, stage) {
				add(stage, commands[name])
			}
		}
	}
	return mine, other
}
