package cli

import "strings"

// pull fetches the current branch from origin and moves it forward. It never makes a merge commit,
// so it works on the default branch too.
func (g gitRunner) pull(v Verb, args []string) int {
	if len(args) != 0 {
		return usage(g.env, v)
	}
	branch := g.branchName()
	if branch == "" {
		return g.refuse(ExitFail, "there is no branch to move, because HEAD is detached. Switch first: vcs git branch switch <name>")
	}
	remote := "refs/remotes/origin/" + branch
	g.note()
	if code := g.run("fetch", "origin", "+refs/heads/"+branch+":"+remote); code != 0 {
		return ExitFail
	}
	count, code := g.query("rev-list", "--left-right", "--count", "HEAD..."+remote)
	ahead, behind, ok := strings.Cut(count, "\t")
	if code != 0 || !ok {
		return g.refuse(ExitFail, "git could not compare %s with origin", branch)
	}
	if ahead != "0" {
		list, _ := g.query("log", "--oneline", remote+"..HEAD")
		return g.refuse(ExitFail, "%s holds %s commit(s) that origin lacks, so it stays where it is. A move would need a merge commit:\n%s", branch, ahead, list)
	}
	if behind == "0" {
		fprintf(g.env.Stdout, "vcs: %s is already at the tip of origin\n", branch)
		return ExitOK
	}
	return g.run("merge", "--ff-only", remote)
}
