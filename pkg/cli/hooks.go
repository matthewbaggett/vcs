package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/hooks"
)

// detected is the result of `vcs hooks detect`.
type detected struct {
	hooks.Mise
	HK    *hooks.HK `json:"hk"`
	Files []string  `json:"hook_files"`
}

// hooksDetect runs `vcs hooks detect`. It reads files, asks mise where each tool is, and asks hk
// for its plan. It runs no step, installs no tool, and never calls the forge.
func hooksDetect(ctx context.Context, v Verb, o opts, env Env) int {
	if len(o.pos) > 1 {
		return usage(env, v)
	}
	root := doctorRoot(ctx, env)
	if len(o.pos) == 1 {
		root = o.pos[0]
	}
	m, err := hooks.LoadMise(root)
	if errors.Is(err, hooks.ErrNoMise) {
		m = hooks.Mise{Tools: []hooks.Tool{}, Tasks: []hooks.Task{}}
		fprintf(env.Stderr, "vcs: %v\n", err)
	} else if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}

	hooks.Finder{
		OnPath: func(name string) bool {
			_, err := exec.LookPath(name)
			return err == nil
		},
		Mise: func(args ...string) bool {
			return env.Exec != nil && env.Exec(ctx, "mise", append([]string{"-C", root}, args...), io.Discard, io.Discard) == 0
		},
	}.Locate(m.Tools)

	res := detected{Mise: m}
	res.HK, err = hooks.LoadHK(ctx, root)
	notRun := errors.Is(err, hooks.ErrNotRun)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		if !notRun {
			return ExitFail
		}
	}
	var hooksDir bytes.Buffer
	if env.Exec != nil && env.Exec(ctx, "git", []string{"-C", root, "rev-parse", "--git-path", "hooks"}, &hooksDir, io.Discard) != 0 {
		hooksDir.Reset()
	}
	if res.Files, err = hooks.Files(root, strings.TrimSpace(hooksDir.String())); err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}

	if o.flags["json"] == "true" {
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		fprintln(env.Stdout, string(b))
	} else {
		for _, t := range m.Tools {
			fprintf(env.Stdout, "tool\t%s\t%s\t%s\n", t.Name, t.Version, t.Found)
		}
		for _, t := range m.Tasks {
			// A command can hold newlines. Keep one row for each task.
			fprintf(env.Stdout, "task\t%s\t%s\n", t.Name, strings.Join(strings.Fields(strings.Join(t.Commands, "; ")), " "))
		}
		printHooks(env, res)
	}

	var missing []string
	for _, t := range m.Tools {
		if t.Found == "missing" {
			missing = append(missing, t.Name)
		}
	}
	if len(missing) > 0 {
		fprintf(env.Stderr, "vcs: not installed: %s. Run: mise install\n", strings.Join(missing, ", "))
		return ExitUnavailable
	}
	if notRun {
		return ExitUnavailable
	}
	return ExitOK
}

// printHooks prints one row for each step and each hook file. A scan cannot tie a step to a
// hook, so its rows have an empty column.
func printHooks(env Env, res detected) {
	if h := res.HK; h != nil {
		for _, k := range h.Hooks {
			if h.Source == "scan" {
				fprintf(env.Stdout, "hook\t%s\t\t%s\n", k.Name, h.Source)
			}
			for _, s := range k.Steps {
				fprintf(env.Stdout, "hook\t%s\t%s\t%s\n", k.Name, s, h.Source)
			}
		}
		for _, s := range h.Steps {
			fprintf(env.Stdout, "hook\t\t%s\t%s\n", s, h.Source)
		}
	}
	for _, f := range res.Files {
		fprintf(env.Stdout, "file\t%s\n", f)
	}
}

// hooksRun runs `vcs hooks run`. It runs one stage with hk and prints one line for each step.
func hooksRun(ctx context.Context, v Verb, o opts, env Env) int {
	if len(o.pos) < 1 || len(o.pos) > 2 || (o.pos[0] == "commit-msg") != (len(o.pos) == 2) {
		return usage(env, v)
	}
	req := hooks.StageRequest{Root: doctorRoot(ctx, env), Stage: o.pos[0], All: o.flags["all"] == "true"}
	if len(o.pos) == 2 {
		file, err := filepath.Abs(o.pos[1])
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		req.MessageFile = file
	}
	run := hooks.RunStage
	if noHK(req.Root) {
		run = runCommonStage(env)
	}
	rep, err := run(ctx, req)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitUnavailable
	}

	printReport(env, rep)

	if o.flags["json"] == "true" {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		fprintln(env.Stdout, string(b))
	}
	return reportCode(rep)
}

// reportCode is 65 when a step did not pass, 69 when a step could not run, and 0 otherwise.
func reportCode(rep hooks.Report) int {
	switch {
	case rep.Count(hooks.StepFailed) > 0:
		return ExitLint
	case rep.Count(hooks.StepNotRun) > 0:
		return ExitUnavailable
	}
	return ExitOK
}

// printReport prints one line for each step, then the counts and the scope, on stderr.
func printReport(env Env, rep hooks.Report) {
	for _, s := range rep.Steps {
		fprintf(env.Stderr, "vcs: check %s/%s: %s\n", rep.Hook, s.Name, s.State)
		for _, line := range strings.Split(strings.TrimRight(s.Output, "\n"), "\n") {
			if line != "" {
				fprintf(env.Stderr, "    %s\n", line)
			}
		}
		if s.Fix != "" {
			fprintf(env.Stderr, "    fix: %s\n", s.Fix)
		}
	}
	fprintf(env.Stderr, "vcs: %s: %d ok, %d failed, %d skipped, %d not run. Scope: %s\n", rep.Hook,
		rep.Count(hooks.StepOK), rep.Count(hooks.StepFailed), rep.Count(hooks.StepSkipped), rep.Count(hooks.StepNotRun), rep.Scope)
}
