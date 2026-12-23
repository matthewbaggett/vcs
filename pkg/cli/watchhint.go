package cli

// After a push or a new pull request, a reminder on standard error names the command that
// watches the checks, so that a red run is not missed.

import (
	"context"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

const watchReminder = "vcs: to watch the checks, run "

// pushedBranches lists the branches that a push sent. A push that only deletes, or that sends
// nothing, gives none. With no refspec the push sends the current branch.
func pushedBranches(args []string, current string) []string {
	var pos []string
	for _, a := range args {
		switch a {
		case "-d", "--delete", "-n", "--dry-run":
			return nil
		}
		if !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
		}
	}
	// The first word is the remote. Each one after it is a refspec.
	var out []string
	for i := 1; i < len(pos); i++ {
		src, dst, both := strings.Cut(strings.TrimPrefix(pos[i], "+"), ":")
		if !both {
			dst = src
		} else if src == "" {
			continue // a refspec with no source deletes
		}
		dst = strings.TrimPrefix(strings.TrimPrefix(dst, "refs/heads/"), "refs/tags/")
		if dst == "HEAD" {
			dst = current
		}
		if dst != "" {
			out = append(out, dst)
		}
	}
	if len(pos) < 2 && current != "" {
		out = append(out, current)
	}
	return out
}

// openPulls gives the open pull request of each branch. Any fault gives an empty result,
// because a reminder must never break a push that worked.
func (g gitRunner) openPulls(ctx context.Context) map[string]int {
	found := map[string]int{}
	h, repo, ok := g.remote()
	if !ok || g.env.NewClient == nil {
		return found
	}
	c, err := g.env.NewClient(h, repo)
	if err != nil {
		return found
	}
	rd, ok := c.(forge.Reader)
	if !ok {
		return found
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	prs, err := rd.PRList(ctx, forge.ListFilter{State: "open"})
	if err != nil {
		return found
	}
	for _, p := range prs {
		found[p.Head] = max(found[p.Head], p.Number)
	}
	return found
}

// watchHint names the command that watches what a push sent: the pull request of the branch
// when it has one, else the runs of the branch.
func (g gitRunner) watchHint(args []string) {
	branches := pushedBranches(args, g.branchName())
	if len(branches) == 0 {
		return
	}
	pulls := g.openPulls(g.ctx)
	for _, b := range branches {
		if n := pulls[b]; n > 0 {
			fprintf(g.env.Stderr, "%svcs pr watch %d\n", watchReminder, n)
			continue
		}
		fprintf(g.env.Stderr, "%svcs ci runs --branch %s --limit 5\n", watchReminder, b)
	}
}
