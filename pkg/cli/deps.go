package cli

// vcs pr deps prints which open pull request has to merge before which. It reads the forge and
// needs no watcher. docs/Plans/watcher.md, "Merge order and blockers", gives the rules.

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func init() {
	Tree = append(Tree, Verb{
		Noun: "pr", Name: "deps",
		Usage:   "vcs pr deps [<n>] [--json]",
		Summary: "Show the merge order of the open pull requests. A pull request comes after another when its base branch is the head branch of that one, or when its body holds a line such as Depends on #12. With a number, show that pull request, each one that must merge before it, and each one that waits for it.",
		Output:  "One row for each pull request, with each one after those it waits for: the number, the numbers that must merge first, why (stacked, declared, or both), and the title. With --json, one object on each line, with number, after, links, and title.",
		Flags:   []Flag{{"--json", "Print one object on each line."}},
		Exits:   []string{"0 done", "1 a call failed, or no open pull request has that number", "64 usage error", "69 this host has no pr list"},
		Hints:   map[string]string{OutOK: "merge from the top of the list down", OutFail: "run vcs pr list to see the open pull requests", OutUsage: "give one pull request number, or none", OutUnavailable: "stop and ask the user. This host has no driver yet"},
	})
}

// depRow is one open pull request and what must merge before it.
type depRow struct {
	Number int       `json:"number"`
	After  []int     `json:"after"`
	Links  []depLink `json:"links"`
	Title  string    `json:"title"`
}

// depLink is one reason for the order. Both kinds are certain.
type depLink struct {
	On   int    `json:"on"`
	Kind string `json:"kind"` // stacked or declared
}

var dependsRe = regexp.MustCompile(`(?im)^[ \t>*-]*depends on:?[ \t]+#(\d+)`)

// depRows links the open pull requests, and puts each one after those it waits for. body gives
// the body of each one by number.
func depRows(prs []forge.PRInfo, body map[int]string) []depRow {
	slices.SortFunc(prs, func(a, b forge.PRInfo) int { return a.Number - b.Number })
	open, heads := map[int]bool{}, map[string]int{}
	for _, p := range prs {
		open[p.Number] = true
		// A pull request from a fork can have main as its head. That name is no stack.
		if p.Head != "main" && p.Head != "master" {
			heads[p.Head] = p.Number
		}
	}
	rows := map[int]depRow{}
	for _, p := range prs {
		r := depRow{Number: p.Number, After: []int{}, Links: []depLink{}, Title: p.Title}
		add := func(on int, kind string) {
			if on == p.Number || !open[on] || slices.Contains(r.Links, depLink{on, kind}) {
				return
			}
			r.Links = append(r.Links, depLink{on, kind})
			if !slices.Contains(r.After, on) {
				r.After = append(r.After, on)
			}
		}
		if on, ok := heads[p.Base]; ok {
			add(on, "stacked")
		}
		for _, m := range dependsRe.FindAllStringSubmatch(body[p.Number], -1) {
			if on, err := strconv.Atoi(m[1]); err == nil {
				add(on, "declared")
			}
		}
		slices.Sort(r.After)
		rows[p.Number] = r
	}
	var out []depRow
	// seen stops a ring of links, which then prints in the order of the numbers.
	seen := map[int]bool{}
	var place func(n int)
	place = func(n int) {
		if seen[n] {
			return
		}
		seen[n] = true
		for _, on := range rows[n].After {
			place(on)
		}
		out = append(out, rows[n])
	}
	for _, p := range prs {
		place(p.Number)
	}
	return out
}

// depChain keeps n, each row that n waits for, and each row that waits for n.
func depChain(rows []depRow, n int) []depRow {
	keep := map[int]bool{n: true}
	// The rows are in merge order, so one pass in each direction finds the whole chain.
	for _, r := range slices.Backward(rows) {
		if keep[r.Number] {
			for _, on := range r.After {
				keep[on] = true
			}
		}
	}
	later := map[int]bool{n: true}
	for _, r := range rows {
		if slices.ContainsFunc(r.After, func(on int) bool { return later[on] }) {
			later[r.Number], keep[r.Number] = true, true
		}
	}
	return slices.DeleteFunc(slices.Clone(rows), func(r depRow) bool { return !keep[r.Number] })
}

// openOrder reads the open pull requests and puts them in merge order. The code is ExitOK
// when both lists are good.
func openOrder(ctx context.Context, c forge.Client, env Env) ([]forge.PRInfo, []depRow, int) {
	rd, ok := c.(forge.Reader)
	if !ok {
		fprintln(env.Stderr, "vcs: this host has no pr list yet")
		return nil, nil, ExitUnavailable
	}
	prs, err := rd.PRList(ctx, forge.ListFilter{State: "open"})
	if err != nil {
		return nil, nil, fail(env, err)
	}
	body := map[int]string{}
	for _, p := range prs {
		view, err := rd.IssueView(ctx, p.Number)
		if err != nil {
			return nil, nil, fail(env, err)
		}
		body[p.Number] = view.Body
	}
	return prs, depRows(prs, body), ExitOK
}

func depsVerb(ctx context.Context, c forge.Client, env Env, o opts, n int) int {
	_, rows, code := openOrder(ctx, c, env)
	if code != ExitOK {
		return code
	}
	if n != 0 {
		if !slices.ContainsFunc(rows, func(r depRow) bool { return r.Number == n }) {
			fprintf(env.Stderr, "vcs: no open pull request has the number %d\n", n)
			return ExitFail
		}
		rows = depChain(rows, n)
	}
	for _, r := range rows {
		if o.flags["json"] == "true" {
			line, err := json.Marshal(r)
			if err != nil {
				return fail(env, err)
			}
			fprintf(env.Stdout, "%s\n", line)
			continue
		}
		after, kinds := make([]string, len(r.After)), []string{}
		for i, on := range r.After {
			after[i] = strconv.Itoa(on)
		}
		for _, l := range r.Links {
			if !slices.Contains(kinds, l.Kind) {
				kinds = append(kinds, l.Kind)
			}
		}
		fprintf(env.Stdout, "%d\t%s\t%s\t%s\n", r.Number, strings.Join(after, ","), strings.Join(kinds, ","), cleanText(r.Title))
	}
	return ExitOK
}
