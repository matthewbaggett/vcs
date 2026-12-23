package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/hooks"
)

// hooksDetect runs `vcs hooks detect`. It reads files and asks mise where each tool is. It never
// installs a tool or calls the forge.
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

	if o.flags["json"] == "true" {
		b, err := json.MarshalIndent(m, "", "  ")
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
	return ExitOK
}
