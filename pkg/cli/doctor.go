package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/doctor"
)

// doctorOptions builds the options of a doctor run. Git runs in root, through the same Exec as the
// git verbs. CI mode reads no user settings and expects no installed git hooks.
func doctorOptions(ctx context.Context, env Env, root string, ci bool) doctor.Options {
	o := doctor.Options{Root: root, Version: env.Version, SkipInstalled: ci}
	if !ci {
		o.Home = envHome(env)
	}
	o.Git = func(args ...string) (string, error) {
		var out bytes.Buffer
		if code := env.Exec(ctx, "git", append([]string{"-C", root}, args...), &out, io.Discard); code != 0 {
			return strings.TrimSpace(out.String()), errors.New("git failed")
		}
		return strings.TrimSpace(out.String()), nil
	}
	return o
}

func envHome(env Env) string {
	if env.Getenv == nil {
		return ""
	}
	if h := env.Getenv("HOME"); h != "" {
		return h
	}
	return env.Getenv("USERPROFILE")
}

// doctorRoot finds the project root: the top of the git checkout, else the working directory.
func doctorRoot(ctx context.Context, env Env) string {
	if env.Exec != nil {
		var out bytes.Buffer
		if env.Exec(ctx, "git", []string{"rev-parse", "--show-toplevel"}, &out, io.Discard) == 0 {
			if top := strings.TrimSpace(out.String()); top != "" {
				return top
			}
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// doctorVerb runs `vcs doctor`. It reads files only, never edits one, and never calls the network.
func doctorVerb(ctx context.Context, v Verb, o opts, env Env) int {
	if len(o.pos) > 1 {
		return usage(env, v)
	}
	root := doctorRoot(ctx, env)
	if len(o.pos) == 1 {
		root = o.pos[0]
	}
	ci := o.flags["ci"] == "true"
	rep := doctor.Run(doctorOptions(ctx, env, root, ci))
	w := env.Stdout
	if ci {
		w = env.Stderr
	}
	if o.flags["json"] == "true" {
		b, err := json.MarshalIndent(struct {
			OK     bool            `json:"ok"`
			Checks []doctor.Result `json:"checks"`
		}{!rep.Failed(), rep.Results}, "", "  ")
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		fprintln(w, string(b))
	} else {
		fprint(w, rep.Text())
	}
	if rep.Failed() {
		return ExitFail
	}
	return ExitOK
}

// doctor runs the settings checks of `vcs doctor` for `vcs git commit`. An unmet rule is a
// warning, and the commit goes on. A project with no .claude/settings.json has not adopted the
// agent rules, so the check skips it.
func (g gitRunner) doctor() {
	top, code := g.query("rev-parse", "--show-toplevel")
	if code != 0 {
		return
	}
	if !isFile(top + "/.claude/settings.json") {
		fprintln(g.env.Stdout, "vcs: check doctor: skipped (no .claude/settings.json)")
		return
	}
	rep := doctor.SettingsReport(doctorOptions(g.ctx, g.env, top, false))
	if !rep.Failed() {
		g.ok("doctor")
		return
	}
	for _, f := range rep.Fixes() {
		fprintf(g.env.Stderr, "vcs: warning: doctor: %s: %s\n", f.Name, f.Message)
	}
	fprintln(g.env.Stderr, "vcs: warning: check doctor: the Claude Code settings let an agent skip vcs. The commit goes on. Make each change above, or run vcs doctor to see every check")
}
