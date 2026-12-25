package cli

import (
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

// lintStaged runs the text check that `vcs git commit` runs on the index.
func lintStaged(ctx context.Context, env Env) int {
	if env.Exec == nil {
		fprintln(env.Stderr, "vcs: this build can't run git")
		return ExitUnavailable
	}
	g := gitRunner{ctx: ctx, env: env}
	if _, code := g.query("rev-parse", "--show-toplevel"); code != 0 {
		fprintln(env.Stderr, "vcs: this directory is not in a git work tree")
		return ExitFail
	}
	if code := g.stagedMarkdown(); code >= 0 {
		return code
	}
	return ExitOK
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
		var found []lint.Finding
		for _, c := range env.Checkers {
			got, err := checkFile(c, file, string(body))
			if err != nil {
				fprintf(env.Stderr, "vcs: lint: %s: %s: %v\n", file, c.Name(), err)
				return ExitLint
			}
			found = append(found, got...)
		}
		// One report for each file, in order of position, whichever checker found it.
		sort.SliceStable(found, func(i, j int) bool {
			if found[i].Line != found[j].Line {
				return found[i].Line < found[j].Line
			}
			return found[i].Column < found[j].Column
		})
		for _, f := range found {
			line := fmt.Sprintf("%s:%d:%d: %s (%s) [%s]", file, f.Line, f.Column, f.Message, f.Rule, f.Checker)
			if reportFinding(env, f, line) {
				stops++
			}
		}
	}
	return lintResult(env, stops, fmt.Sprintf("vcs: lint files: ok (%d file(s))\n", len(files)))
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
