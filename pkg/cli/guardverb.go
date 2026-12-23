package cli

import (
	"context"
	"os"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/toolguard"
)

// guardVerb runs `vcs guard`. It writes nothing but the refusal to standard output.
func guardVerb(ctx context.Context, v Verb, o opts, env Env) int {
	if len(o.pos) != 0 {
		return usage(env, v)
	}
	in := env.Stdin
	if in == nil {
		in = strings.NewReader("")
	}
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	if err := toolguard.Run(ctx, in, env.Stdout, toolguard.Env{Getenv: env.Getenv, Dir: dir}); err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	return ExitOK
}
