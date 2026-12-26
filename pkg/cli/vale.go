package cli

import (
	"os"
	"strings"

	valecli "github.com/matthewbaggett/vale/v3/cli"
)

// grammarsURLVar is the variable that Vale reads for the address of its grammar files.
const grammarsURLVar = "VALE_GRAMMARS_URL"

// grammarsURL is the upstream release that holds the grammar files. A test changes it.
var grammarsURL = "https://github.com/vale-cli/vale/releases/download/v3.28.1"

// valeMain runs the Vale command line. `vcs vale` passes every argument through and returns
// the exit code unchanged, so it matches the vale binary. It skips the flag parser, the verb
// hints, and the prose checkers, because none of them may change the output.
func valeMain(args []string, env Env) int {
	// Vale picks the address of its grammar files from its release number, and the fork in
	// this build has none. So `vale sync` gets the address here.
	if os.Getenv(grammarsURLVar) == "" {
		_ = os.Setenv(grammarsURLVar, grammarsURL)
		defer func() { _ = os.Unsetenv(grammarsURLVar) }()
	}
	return valecli.Run(args, env.Stdin, env.Stdout, env.Stderr)
}

// ValeConfigArg returns the path of the Vale config that the caller named: the value of the
// --vale-config flag, else $VCS_VALE_CONFIG, else "". `vcs vale`, `vcs lexi`, and `vcs alex` pass
// their arguments to another program, so a flag there never counts.
func ValeConfigArg(args []string, getenv func(string) string) string {
	if len(args) > 0 && (args[0] == "vale" || args[0] == "lexi" || args[0] == "alex") {
		return getenv("VCS_VALE_CONFIG")
	}
	for i := 0; i < len(args); i++ {
		if args[i] == "--vale-config" && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(args[i], "--vale-config="); ok {
			return v
		}
	}
	return getenv("VCS_VALE_CONFIG")
}
