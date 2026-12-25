package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/guard"
	"git.grey.ooo/packages/vcs/pkg/lint"
)

// lintVerb runs the verbs of `vcs lint`. Each one checks text and sends nothing.
func lintVerb(ctx context.Context, v Verb, o opts, env Env) int {
	switch v.Name {
	case "rules":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
		return lintRules(o, env)
	case "why":
		if len(o.pos) != 1 {
			return usage(env, v)
		}
		return lintWhy(o, env)
	case "allow":
		if len(o.pos) != 1 {
			return usage(env, v)
		}
		return lintAllow(ctx, o.pos[0], o.flags["by-agent"] == "true", env)
	case "files":
		return lintFiles(ctx, o.pos, env)
	case "staged":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
		return lintStaged(ctx, env)
	}
	if len(o.pos) != 0 {
		return usage(env, v)
	}
	return lintStdin(v, env)
}

// lintStdin checks a title or a body from stdin with the checks of a send.
func lintStdin(v Verb, env Env) int {
	if env.Stdin == nil {
		return usage(env, v)
	}
	raw, err := io.ReadAll(env.Stdin)
	if err != nil {
		fprintf(env.Stderr, "vcs: cannot read stdin: %v\n", err)
		return ExitFail
	}
	text := string(raw)
	if r := guard.Credit(text); len(r) > 0 {
		fprintf(env.Stderr, "vcs: guard: %s\n", r[0])
		return ExitLint
	}
	found, err := lint.Run(text, env.Checkers...)
	stops := 0
	for _, f := range found {
		if reportFinding(env, f, f.String()) {
			stops++
		}
	}
	if err != nil {
		fprintf(env.Stderr, "vcs: lint: %v\n", err)
		return ExitLint
	}
	return lintResult(env, stops, "vcs: lint text: ok\n")
}

// reportFinding prints one finding and tells whether it stops a send.
func reportFinding(env Env, f lint.Finding, line string) bool {
	if env.Advisory != nil && env.Advisory(f) {
		fprintf(env.Stderr, "vcs: lint: advisory: %s\n", line)
		return false
	}
	fprintf(env.Stderr, "vcs: lint: %s\n", line)
	return true
}

// lintResult ends a lint verb. It prints ok when nothing stops a send.
func lintResult(env Env, stops int, ok string) int {
	if stops > 0 {
		fprintf(env.Stderr, "vcs: lint: %d finding(s)\n", stops)
		fprintln(env.Stderr, ruleSourceNote)
		return ExitLint
	}
	fprint(env.Stdout, ok)
	return ExitOK
}

// lintStaged checks the staged Markdown of the index. Vale runs with the .vale.ini at the top of
// the work tree, as in `vcs git commit`. The inclusive-language check runs too.
func lintStaged(ctx context.Context, env Env) int {
	if env.Exec == nil {
		fprintln(env.Stderr, "vcs: this build can't run git")
		return ExitUnavailable
	}
	g := gitRunner{ctx: ctx, env: env}
	top, code := g.query("rev-parse", "--show-toplevel")
	if code != 0 {
		fprintln(env.Stderr, "vcs: this directory is not in a git work tree")
		return ExitFail
	}
	list, code := g.query("diff", "--cached", "--name-only", "--diff-filter=ACM", "-z", "--", "*.md")
	if code != 0 {
		fprintln(env.Stderr, "vcs: git could not list the staged files")
		return ExitFail
	}
	var files []string
	for _, f := range strings.Split(list, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		fprintln(env.Stdout, "vcs: lint staged: skipped (no staged Markdown)")
		return ExitOK
	}
	checkers, err := stagedCheckers(env, top)
	if err != nil {
		fprintf(env.Stderr, "vcs: lint: Vale cannot start: %v\n", err)
		return ExitLint
	}
	stops := 0
	for _, f := range files {
		var body bytes.Buffer
		if c := env.Exec(ctx, "git", []string{"show", ":" + f}, &body, &bytes.Buffer{}); c != 0 {
			fprintf(env.Stderr, "vcs: git could not read %s from the index\n", f)
			return ExitFail
		}
		n, code := lintOne(env, checkers, f, filepath.Join(top, f), body.String())
		if code != ExitOK {
			return code
		}
		stops += n
	}
	return lintResult(env, stops, fmt.Sprintf("vcs: lint staged: ok (%d file(s))\n", len(files)))
}

// stagedCheckers gives the checkers of the staged files. The Vale of the working directory
// makes way for the Vale of the .vale.ini at the top of the work tree.
func stagedCheckers(env Env, top string) ([]lint.Checker, error) {
	var out []lint.Checker
	for _, c := range env.Checkers {
		if _, vale := c.(*lint.Vale); !vale {
			out = append(out, c)
		}
	}
	if ini := filepath.Join(top, ".vale.ini"); env.NewVale != nil && isFile(ini) {
		v, err := env.NewVale(ini)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// lintFiles checks files on disk. A directory stands for the Markdown files in it. With no
// path, it checks the Markdown files that git tracks in the current directory.
func lintFiles(ctx context.Context, paths []string, env Env) int {
	files, err := lintPaths(ctx, paths, env)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	if len(files) == 0 {
		fprintln(env.Stdout, "vcs: lint files: skipped (no Markdown)")
		return ExitOK
	}
	stops := 0
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		n, code := lintOne(env, env.Checkers, file, file, string(body))
		if code != ExitOK {
			return code
		}
		stops += n
	}
	return lintResult(env, stops, fmt.Sprintf("vcs: lint files: ok (%d file(s))\n", len(files)))
}

// lintOne runs each checker on the text of one file and prints one report, in order of
// position. name goes into the report, and path is what Vale matches its sections on. It
// returns the number of findings that stop a send, and an exit code when a checker fails.
func lintOne(env Env, checkers []lint.Checker, name, path, body string) (int, int) {
	var found []lint.Finding
	for _, c := range checkers {
		got, err := checkFile(c, path, body)
		if err != nil {
			fprintf(env.Stderr, "vcs: lint: %s: %s: %v\n", name, c.Name(), err)
			return 0, ExitLint
		}
		found = append(found, got...)
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Line != found[j].Line {
			return found[i].Line < found[j].Line
		}
		return found[i].Column < found[j].Column
	})
	stops := 0
	for _, f := range found {
		if reportFinding(env, f, fmt.Sprintf("%s:%d:%d: %s (%s) [%s]", name, f.Line, f.Column, f.Message, f.Rule, f.Checker)) {
			stops++
		}
	}
	return stops, ExitOK
}

// checkFile runs one checker on a file. Vale gets the path, so that the sections of the
// .vale.ini that name a path apply.
func checkFile(c lint.Checker, file, body string) ([]lint.Finding, error) {
	v, ok := c.(*lint.Vale)
	if !ok {
		return c.Check(body)
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	return v.CheckAs(abs, body)
}

// lintPaths turns the arguments of `vcs lint files` into a list of files.
func lintPaths(ctx context.Context, paths []string, env Env) ([]string, error) {
	if len(paths) == 0 {
		return trackedMarkdown(ctx, env)
	}
	var out []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			out = append(out, p)
			continue
		}
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && path != p && strings.HasPrefix(d.Name(), "."):
				return filepath.SkipDir
			case d.Type().IsRegular() && strings.HasSuffix(d.Name(), ".md"):
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// trackedMarkdown lists the Markdown files that git tracks here. It leaves out a symlink and a
// file that the work tree no longer holds.
func trackedMarkdown(ctx context.Context, env Env) ([]string, error) {
	if env.Exec == nil {
		return nil, errors.New("this build can't run git. Name the files to check")
	}
	list, code := gitRunner{ctx: ctx, env: env}.query("ls-files", "-z", "--", "*.md")
	if code != 0 {
		return nil, errors.New("git could not list the files. Name the files to check")
	}
	var out []string
	for _, f := range strings.Split(list, "\x00") {
		if st, err := os.Lstat(f); f != "" && err == nil && st.Mode().IsRegular() {
			out = append(out, f)
		}
	}
	return out, nil
}

// valeChoice gives the Vale config that the caller named, or "".
func valeChoice(o opts, env Env) string {
	if f := o.flags["vale-config"]; f != "" {
		return f
	}
	return env.Getenv("VCS_VALE_CONFIG")
}

// lintRules lists the active rules.
func lintRules(o opts, env Env) int {
	wd, err := os.Getwd()
	if err != nil {
		return fail(env, err)
	}
	rules, err := lint.Describe(wd, valeChoice(o, env))
	if err != nil {
		return fail(env, err)
	}
	for _, r := range rules {
		row(env, r.Checker, r.Name, r.Level, r.File)
	}
	return ExitOK
}

// lintWhy explains one rule.
func lintWhy(o opts, env Env) int {
	wd, err := os.Getwd()
	if err != nil {
		return fail(env, err)
	}
	rule := o.pos[0]
	e, err := lint.Explain(wd, valeChoice(o, env), rule)
	if err != nil {
		return fail(env, err)
	}
	if e == nil {
		fprintf(env.Stderr, "vcs: no rule %q. Give the rule that a finding names, as vcs lint rules lists it\n", rule)
		return ExitFail
	}
	fprintf(env.Stdout, "%s (%s)\n\n%s\n", e.Rule, e.Checker, e.Message)
	if e.Link != "" {
		fprintf(env.Stdout, "See: %s\n", e.Link)
	}
	if e.File != "" {
		fprintf(env.Stdout, "Defined in: %s\n", e.File)
	}
	fprintf(env.Stdout, "\nTo fix it, change the text as the message says. To except the rule in this project, run vcs lint allow %s\n", e.Rule)
	return ExitOK
}

// lintAllow adds an exception to the .vcs.toml at the top of the work tree.
func lintAllow(ctx context.Context, entry string, byAgent bool, env Env) int {
	// An exception weakens the lint. So an agent says so in the command, where a permission rule of
	// the user can match it.
	if env.AgentSession() && !byAgent {
		fprintln(env.Stderr, "vcs: lint allow: an agent does not add an exception on its own. Ask the user, then run the command with --by-agent")
		return ExitFail
	}
	path := lint.AllowName
	if env.Exec != nil {
		if top, code := (gitRunner{ctx: ctx, env: env}).query("rev-parse", "--show-toplevel"); code == 0 && top != "" {
			path = filepath.Join(top, lint.AllowName)
		}
	}
	added, err := lint.Allow(path, entry)
	if err != nil {
		return fail(env, err)
	}
	if !added {
		fprintf(env.Stdout, "vcs: lint allow: %s already has %q\n", path, entry)
		return ExitOK
	}
	fprintf(env.Stdout, "vcs: lint allow: added %q to %s. Commit that file\n", entry, path)
	return ExitOK
}
