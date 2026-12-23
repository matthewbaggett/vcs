package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"

	"git.grey.ooo/packages/vcs/pkg/hooks"
)

// The states of one installed hook.
const (
	hookOK      = "ok"
	hookMissing = "missing"
	hookStale   = "stale"
)

type hookState struct {
	Stage string `json:"stage"`
	State string `json:"state"`
	Why   string `json:"why,omitempty"`
}

// hooksCheck runs `vcs hooks check`. It compares the stages of hk.pkl with the hooks that git
// would run. It writes nothing.
func hooksCheck(ctx context.Context, v Verb, o opts, env Env) int {
	if len(o.pos) > 1 {
		return usage(env, v)
	}
	root := doctorRoot(ctx, env)
	if len(o.pos) == 1 {
		abs, err := filepath.Abs(o.pos[0])
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		root = abs
	}
	g := gitRunner{ctx: ctx, env: env, dir: root}
	declared, code := g.declared(root, hooks.Stages...)
	if code >= 0 {
		return code
	}
	mine, other := g.installedHooks(hooks.Stages...)

	states := []hookState{}
	bad := false
	for _, stage := range hooks.Stages {
		s := hookState{Stage: stage, State: hookOK}
		switch {
		case slices.Contains(declared, stage) && other[stage]:
			s.State, s.Why = hookStale, "a hook of git does not call hk run "+stage
		case slices.Contains(declared, stage) && !mine[stage]:
			s.State, s.Why = hookMissing, "hk.pkl declares the stage, and git has no hook for it"
		case !slices.Contains(declared, stage) && mine[stage]:
			s.State, s.Why = hookStale, "a hook calls hk, and hk.pkl declares no such stage"
		case !slices.Contains(declared, stage):
			continue
		}
		bad = bad || s.State != hookOK
		states = append(states, s)
	}

	if o.flags["json"] == "true" {
		b, err := json.MarshalIndent(states, "", "  ")
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		fprintln(env.Stdout, string(b))
	} else {
		for _, s := range states {
			row(env, s.Stage, s.State, s.Why)
		}
	}
	if len(states) == 0 {
		fprintln(env.Stderr, "vcs: hk.pkl declares no hook here, so there is none to install")
	}
	if bad {
		fprintln(env.Stderr, "vcs: fix: hk install. Remove a hook of your own first, when it must give way to hk")
		return ExitFail
	}
	return ExitOK
}
