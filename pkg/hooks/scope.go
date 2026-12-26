package hooks

import (
	"context"
	"strings"
)

// The kinds of scope.
const (
	ScopeStaged = "staged"
	ScopeRange  = "range"
	ScopeTree   = "tree"
)

// Scope is the part of the checkout that a hook run covers.
type Scope struct {
	Kind string
	// Files lists the changed files. It is nil for the whole tree.
	Files []string
	// Base is the commit that the change starts from. It can be empty.
	Base string
	// Reason says why vcs chose this scope.
	Reason string
}

// Env returns the variables that a step needs to use the same base.
func (s Scope) Env() []string {
	if s.Base == "" {
		return nil
	}
	return []string{"BASE_SHA=" + s.Base}
}

// Args returns the flags that give hk this scope. Staged files are the default of hk.
func (s Scope) Args() []string {
	switch s.Kind {
	case ScopeRange:
		return []string{"--from-ref", s.Base, "--to-ref", "HEAD"}
	case ScopeTree:
		return []string{"--all"}
	}
	return nil
}

// ResolveScope picks the scope of one stage in the checkout at dir. A git call that fails never
// narrows a run. It widens the run to the whole tree.
func ResolveScope(ctx context.Context, dir, stage string) Scope {
	git := func(args ...string) (string, bool) {
		out, _, err := run(ctx, dir, "git", args...)
		return out, err == nil
	}
	switch stage {
	case "pre-commit", "commit-msg":
		return stagedScope(git)
	case "pre-push":
		return pushScope(git)
	}
	return tree("the stage " + stage + " has no narrow scope")
}

type gitFunc func(args ...string) (string, bool)

func tree(why string) Scope {
	return Scope{Kind: ScopeTree, Reason: "whole tree (" + why + ")"}
}

func stagedScope(git gitFunc) Scope {
	out, ok := git("diff", "--cached", "--name-only", "--diff-filter=ACMR", "-z")
	if !ok {
		return tree("git cannot list the staged files")
	}
	s := Scope{Kind: ScopeStaged, Files: split(out), Reason: "staged files"}
	// A repository with no commit has no HEAD, so it has no base.
	if head, ok := git("rev-parse", "--verify", "--quiet", "HEAD"); ok {
		s.Base = strings.TrimSpace(head)
	}
	return s
}

// pushScope takes the commits since the upstream, else since the default branch of origin. After
// a merge of the default branch, it takes only the changes of the branch itself.
func pushScope(git gitFunc) Scope {
	var defaults []string
	if head, ok := git("symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); ok {
		defaults = append(defaults, strings.TrimSpace(head))
	}
	defaults = append(defaults, "origin/main", "origin/master")
	for _, ref := range append([]string{"@{upstream}"}, defaults...) {
		if _, ok := git("rev-parse", "--verify", "--quiet", ref+"^{commit}"); !ok {
			continue
		}
		base, ok := git("merge-base", ref, "HEAD")
		if !ok {
			return tree("no common commit with " + ref)
		}
		sha := strings.TrimSpace(base)
		if ref == "@{upstream}" {
			sha, ref = pastMerge(git, defaults, sha, ref)
		}
		out, ok := git("diff", "--name-only", "--diff-filter=d", "-z", sha, "HEAD")
		if !ok {
			return tree("git cannot list the changes since " + ref)
		}
		return Scope{Kind: ScopeRange, Base: sha, Files: split(out), Reason: "commits since " + ref}
	}
	return tree("no upstream and no default branch")
}

// pastMerge moves the base when HEAD holds commits of the default branch that base lacks. A diff
// from the old base would then hold files that only the default branch changed. The new base is
// the common commit with the default branch. Else it returns base and ref as they are.
func pastMerge(git gitFunc, defaults []string, base, ref string) (string, string) {
	for _, d := range defaults {
		out, ok := git("merge-base", d, "HEAD")
		if !ok {
			continue
		}
		common := strings.TrimSpace(out)
		if _, old := git("merge-base", "--is-ancestor", common, base); old {
			return base, ref
		}
		return common, d
	}
	return base, ref
}

// split cuts the zero-ended names of a git -z listing.
func split(out string) []string {
	names := []string{}
	for _, n := range strings.Split(out, "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names
}
