package cli

// vcs pr waiting prints what each open pull request waits on, and who has the next move. It
// reads the forge and needs no watcher. docs/Plans/watcher.md gives the table of the waits.

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func init() {
	Tree = append(Tree, Verb{
		Noun: "pr", Name: "waiting",
		Usage:   "vcs pr waiting [<n>] [--json]",
		Summary: "Show what each open pull request waits on, and from whom. A draft, a conflict, or a red check waits on the person who opened it. A running check waits on CI. A requested review names each reviewer. A pull request also waits on each one that must merge before it. With a number, show that pull request only. It does not read reviews, approval rules, or comments.",
		Output:  "One row for each wait: the number, what it waits on (draft, conflict, red-check, running-check, review, pull-request, or nothing), who has the next move, and the title. With --json, one object on each line, with number, on, who, and title.",
		Flags:   []Flag{{"--json", "Print one object on each line."}},
		Exits:   []string{"0 done", "1 a call failed, or no open pull request has that number", "64 usage error", "69 this host has no pr list"},
		Hints:   map[string]string{OutOK: "do the waits that name you, then run vcs pr waiting again", OutFail: "run vcs pr list to see the open pull requests", OutUsage: "give one pull request number, or none", OutUnavailable: "stop and ask the user. This host has no driver yet"},
	})
}

// waitRow is one thing that a pull request waits on.
type waitRow struct {
	Number int    `json:"number"`
	On     string `json:"on"`
	Who    string `json:"who"`
	Title  string `json:"title"`
}

// waitsOf lists the waits of one pull request. after holds the pull requests before it.
func waitsOf(p forge.PRInfo, s forge.PRStatus, after []int) []waitRow {
	var out []waitRow
	add := func(on, who string) { out = append(out, waitRow{Number: p.Number, On: on, Who: who, Title: p.Title}) }
	author := p.Author
	if author == "" {
		author = "author"
	}
	if s.Draft {
		add("draft", author)
	}
	// Forgejo says that a draft cannot merge, so only a named file counts for a draft.
	if len(s.ConflictedFiles) > 0 || !s.Draft && !s.Mergeable {
		add("conflict", author)
	}
	switch s.CI {
	case "failure", "error":
		add("red-check", author)
	case "pending":
		add("running-check", "CI")
	}
	for _, r := range p.Reviewers {
		add("review", r)
	}
	for _, on := range after {
		add("pull-request", "#"+strconv.Itoa(on))
	}
	if len(out) == 0 {
		add("nothing", "-")
	}
	return out
}

func waitingVerb(ctx context.Context, c forge.Client, env Env, o opts, n int) int {
	prs, rows, code := openOrder(ctx, c, env)
	if code != ExitOK {
		return code
	}
	if n != 0 {
		if !slices.ContainsFunc(rows, func(r depRow) bool { return r.Number == n }) {
			fprintf(env.Stderr, "vcs: no open pull request has the number %d\n", n)
			return ExitFail
		}
		rows = slices.DeleteFunc(rows, func(r depRow) bool { return r.Number != n })
	}
	for _, r := range rows {
		i := slices.IndexFunc(prs, func(p forge.PRInfo) bool { return p.Number == r.Number })
		s, err := c.PRStatus(ctx, r.Number)
		if err != nil {
			return fail(env, err)
		}
		for _, w := range waitsOf(prs[i], s, r.After) {
			if o.flags["json"] == "true" {
				line, err := json.Marshal(w)
				if err != nil {
					return fail(env, err)
				}
				fprintf(env.Stdout, "%s\n", line)
				continue
			}
			fprintf(env.Stdout, "%d\t%s\t%s\t%s\n", w.Number, w.On, cleanText(w.Who), strings.ReplaceAll(cleanText(w.Title), "\n", " "))
		}
	}
	return ExitOK
}
