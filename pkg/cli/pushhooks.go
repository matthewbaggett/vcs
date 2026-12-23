package cli

import (
	"context"
	"slices"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/hooks"
)

const prePush = "pre-push"

// pushHooks runs the pre-push stage that hk.pkl declares, before git push. skip says that git must
// skip its own hook, so that the stage runs once. It gives a negative code to continue.
func (g gitRunner) pushHooks(top string, args []string) (skip bool, code int) {
	// A delete sends no commit, so there is nothing to check.
	if slices.Contains(args, "--delete") || slices.Contains(args, "-d") {
		return false, -1
	}
	if noHK(top) {
		scope := hooks.ResolveScope(g.ctx, top, prePush)
		if !pushesHead(args, g.branchName()) {
			scope = hooks.Scope{Kind: hooks.ScopeTree, Reason: "whole tree (the push sends another ref)"}
		}
		return false, g.common(top, prePush, scope)
	}
	declared, code := g.declared(top, prePush)
	if code >= 0 || len(declared) == 0 {
		return false, code
	}
	covered := pushesHead(args, g.branchName())
	mine, other := g.installedHooks(prePush)
	// The hk script of git reads the refs that git sends. It covers a push that the run here cannot.
	if !covered && mine[prePush] {
		fprintf(g.env.Stdout, "vcs: check %s: the git hook runs it\n", prePush)
		return false, -1
	}
	if code := g.stage(top, prePush, "", !covered); code >= 0 {
		return false, code
	}
	return covered && !other[prePush], -1
}

// pushesHead says that the arguments of git push send the current branch to origin and no other
// ref. An unknown argument gives false.
func pushesHead(args []string, branch string) bool {
	flags := []string{"-u", "--set-upstream", "-q", "--quiet", "-v", "--verbose", "--progress", "--no-progress"}
	remote := false
	for _, a := range args {
		switch {
		case slices.Contains(flags, a):
		case strings.HasPrefix(a, "-"):
			return false
		case !remote:
			if a != "origin" {
				return false
			}
			remote = true
		case branch == "" || (a != "HEAD" && a != branch && a != branch+":"+branch):
			return false
		}
	}
	return true
}

// beforePR runs pre-push before vcs opens a pull request for the current branch, when that branch
// holds a commit that origin lacks. It runs no git push. It returns the exit code of the check.
func beforePR(ctx context.Context, head string, env Env) int {
	g := gitRunner{ctx: ctx, env: env}
	if env.Exec == nil {
		return ExitOK
	}
	top, code := g.query("rev-parse", "--show-toplevel")
	if code != 0 || top == "" {
		return ExitOK
	}
	if g.branchName() != head {
		return ExitOK
	}
	// A count that git cannot give means that origin does not hold the branch yet.
	if n, code := g.query("rev-list", "--count", "origin/"+head+"..HEAD"); code == 0 && n == "0" {
		return ExitOK
	}
	if noHK(top) {
		if c := g.common(top, prePush, hooks.ResolveScope(ctx, top, prePush)); c >= 0 {
			return c
		}
		return ExitOK
	}
	declared, c := g.declared(top, prePush)
	if c >= 0 {
		return c
	}
	if len(declared) > 0 {
		if c := g.stage(top, prePush, "", false); c >= 0 {
			return c
		}
	}
	return ExitOK
}
