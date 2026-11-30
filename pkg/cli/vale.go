package cli

import valecli "github.com/matthewbaggett/vale/v3/cli"

// valeMain runs the Vale command line. `vcs vale` passes every argument through and returns
// the exit code unchanged, so it matches the vale binary. It skips the flag parser, the verb
// hints, and the prose checkers, because none of them may change the output.
func valeMain(args []string, env Env) int {
	return valecli.Run(args, env.Stdin, env.Stdout, env.Stderr)
}
