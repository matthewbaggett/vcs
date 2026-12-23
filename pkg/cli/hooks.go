package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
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
