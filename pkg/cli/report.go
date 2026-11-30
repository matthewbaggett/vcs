package cli

import (
	"fmt"
	"os"

	"git.grey.ooo/packages/vcs/pkg/scenario"
)

// reportVerb runs `vcs docs report`. It runs this binary on the fixed scenario of pkg/scenario.
func reportVerb(v Verb, o opts, env Env) int {
	_, write := o.flags["write"]
	_, check := o.flags["check"]
	if len(o.pos) > 1 || (write && len(o.pos) != 1) || (write && check) {
		return usage(env, v)
	}
	if env.Self == "" {
		fmt.Fprintln(env.Stderr, "vcs: this build can't find its own file")
		return ExitUnavailable
	}
	baseline := ""
	if len(o.pos) == 1 && !write {
		// A missing baseline is no error. The report then has no changes part.
		if b, err := os.ReadFile(o.pos[0]); err == nil {
			baseline = string(b)
		} else if !os.IsNotExist(err) {
			fmt.Fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
	}
	results, err := scenario.Run(env.Self, scenario.Steps())
	if err != nil {
		fmt.Fprintf(env.Stderr, "vcs: the scenario failed: %v\n", err)
		return ExitFail
	}
	if write {
		if err := os.WriteFile(o.pos[0], []byte(scenario.Report(results, "")), 0o644); err != nil {
			fmt.Fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		fmt.Fprintln(env.Stdout, o.pos[0])
		return ExitOK
	}
	fmt.Fprint(env.Stdout, scenario.Report(results, baseline))
	if check && baseline != "" && scenario.Changes(baseline, results) != scenario.NoChange {
		return ExitFail
	}
	return ExitOK
}
