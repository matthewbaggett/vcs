package cli

// vcs pr waiting prints what each open pull request waits on, and who has the next move. It
// reads the forge and needs no watcher. docs/Plans/watcher.md gives the table of the waits.

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func init() {
	Tree = append(Tree, Verb{
		Noun: "pr", Name: "waiting",
		Usage:   "vcs pr waiting [<n>] [--json]",
		Summary: "Show what each open pull request waits on, and from whom. A draft, a conflict, or a red check waits on the person who opened it. A running check waits on CI. A requested review names each reviewer. Requested changes wait on the person who opened it, and name the reviewer. Too few approvals for the branch rule show the count that is still missing. A comment with no reply waits on the person that it names with @, or else on the person who opened it. A pull request also waits on each one that must merge before it. With a number, show that pull request only.",
		Output:  "One row for each wait: the number, what it waits on, who has the next move, and the title. A wait is draft, conflict, red-check, or running-check. It can also be review, changes, approval, or approval-unknown. The last ones are comment, pull-request, and nothing. With --json, one object on each line, with number, on, who, and title.",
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

// talk is what the reviews and comments of a pull request say about its next move.
type talk struct {
	changes  []string // each reviewer whose newest verdict asks for changes
	approved int
	from, to string // the writer of a comment with no reply, and who it waits on
}

var mentionRe = regexp.MustCompile(`(?:^|\s)@([A-Za-z0-9][A-Za-z0-9_.-]*[A-Za-z0-9_]|[A-Za-z0-9])`)

// talkOf reads the reviews and the comments. A comment has no reply when the person who
// opened the pull request wrote nothing after it.
func talkOf(author string, rows []forge.FeedbackRow) talk {
	var t talk
	at := func(r forge.FeedbackRow) time.Time {
		when, _ := time.Parse(time.RFC3339, r.Created)
		return when
	}
	slices.SortStableFunc(rows, func(a, b forge.FeedbackRow) int { return at(a).Compare(at(b)) })
	verdict := map[string]string{}
	for _, r := range rows {
		if r.Kind == "review" && (r.State == "approved" || r.State == "changes_requested") {
			verdict[r.User] = r.State
		}
		switch {
		case r.User == author:
			t.from, t.to = "", ""
		// A review with a verdict and no text asks for no reply. A settled thread needs none.
		case r.Resolved == "true" || strings.TrimSpace(r.Body) == "" || r.State == "approved" || r.State == "changes_requested":
		default:
			t.from, t.to = r.User, author
			if m := mentionRe.FindStringSubmatch(r.Body); m != nil {
				t.to = m[1]
			}
		}
	}
	for user, state := range verdict {
		if state == "approved" {
			t.approved++
		} else {
			t.changes = append(t.changes, user)
		}
	}
	slices.Sort(t.changes)
	return t
}

// approvalsFor gives the approvals that the rule of a base branch needs. A rule with the name of
// the branch wins over a pattern.
func approvalsFor(rules []forge.Protection, base string) int {
	need := 0
	for _, r := range rules {
		if r.Rule == base {
			return r.Approvals
		}
		if ok, err := path.Match(r.Rule, base); err == nil && ok {
			need = max(need, r.Approvals)
		}
	}
	return need
}

// waitsOf lists the waits of one pull request. need is the approvals of its base branch. A value
// below zero means that the rules are unknown. after holds the pull requests before it.
func waitsOf(p forge.PRInfo, s forge.PRStatus, t talk, need int, after []int) []waitRow {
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
	for _, r := range t.changes {
		add("changes", author+", asked by "+r)
	}
	switch {
	case need < 0:
		add("approval-unknown", "-")
	case need > t.approved:
		add("approval", strconv.Itoa(need-t.approved)+" more")
	}
	if t.from != "" {
		who := t.to
		if who == "" {
			who = author
		}
		add("comment", who+", asked by "+t.from)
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
	prs, rows, code := openOrder(ctx, c, env, false)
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
	// A token that cannot read the branch rules leaves the approvals unknown.
	var rules []forge.Protection
	known := false
	if pl, ok := c.(forge.ProtectionLister); ok {
		var err error
		rules, err = pl.ProtectionList(ctx)
		known = err == nil
	}
	fr, reads := c.(forge.FeedbackReader)
	for _, r := range rows {
		i := slices.IndexFunc(prs, func(p forge.PRInfo) bool { return p.Number == r.Number })
		s, err := c.PRStatus(ctx, r.Number)
		if err != nil {
			return fail(env, err)
		}
		var said []forge.FeedbackRow
		if reads {
			if said, err = fr.Feedback(ctx, r.Number); err != nil {
				return fail(env, err)
			}
		}
		need := -1
		if known {
			need = approvalsFor(rules, prs[i].Base)
		}
		for _, w := range waitsOf(prs[i], s, talkOf(prs[i].Author, said), need, r.After) {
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
