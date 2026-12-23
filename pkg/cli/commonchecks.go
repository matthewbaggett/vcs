package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"git.grey.ooo/packages/vcs/pkg/hooks"
)

// noHK says that top is a checkout with no hk.pkl, so the common set is the fallback.
func noHK(top string) bool {
	if _, err := os.Lstat(filepath.Join(top, ".git")); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(top, "hk.pkl"))
	return os.IsNotExist(err)
}

// common runs the built-in checks of a stage, unless git has a hook of the project for it. It
// gives a negative code to continue.
func (g gitRunner) common(top, stage string, scope hooks.Scope) int {
	if mine, other := g.installedHooks(stage); mine[stage] || other[stage] {
		return -1
	}
	rep, err := hooks.RunCommon(g.ctx, top, stage, scope)
	if err != nil {
		return g.refuse(ExitFail, "%v", err)
	}
	return g.commonReport(rep)
}

func (g gitRunner) commonReport(rep hooks.Report) int {
	if len(rep.Steps) == 0 {
		return -1
	}
	fprintln(g.env.Stderr, "vcs: this project has no hk.pkl, so vcs runs its common set. That set is weaker than a hook of the project")
	printReport(g.env, rep)
	if code := reportCode(rep); code != ExitOK {
		return g.refuse(code, "%s did not pass. Read the output above", rep.Hook)
	}
	return -1
}

// runCommonStage runs the common set for vcs hooks run. It holds the checks of vcs itself too.
func runCommonStage(env Env) func(context.Context, hooks.StageRequest) (hooks.Report, error) {
	return func(ctx context.Context, req hooks.StageRequest) (hooks.Report, error) {
		g := gitRunner{ctx: ctx, env: env, dir: req.Root}
		if req.Stage == commitMsg {
			b, err := os.ReadFile(req.MessageFile)
			if err != nil {
				return hooks.Report{}, err
			}
			if g.text(string(b), "commit message") >= 0 {
				return hooks.Report{}, errors.New("the commit message did not pass. Read the output above")
			}
		}
		if req.Stage == preCommit && (g.branchOK() >= 0 || g.stagedMarkdown() >= 0) {
			return hooks.Report{}, errors.New("a check of vcs did not pass. Read the output above")
		}
		scope := hooks.ResolveScope(ctx, req.Root, req.Stage)
		if req.All {
			scope = hooks.Scope{Kind: hooks.ScopeTree, Reason: "whole tree (asked for)"}
		}
		return hooks.RunCommon(ctx, req.Root, req.Stage, scope)
	}
}
