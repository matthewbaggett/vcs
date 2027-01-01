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
		Summary: "Show the merge order of the open pull requests. A pull request comes after another when its base is the branch of that one. The same holds for a line such as Depends on #12 in its body, and for a dependency on the forge. Two more links are guesses, with a ? after the name. One guess is that it holds the head commit of the other. The other is that both change one file. Then the higher number comes second. With a number, show that pull request, each one that must merge before it, and each one that waits for it.",
		Output:  "One row for each pull request, with each one after those it waits for: the number, the numbers that must merge first, why, and the title. The reasons have the names stacked, declared, recorded, commits?, and files?. With --json, one object on each line, with number, after, links, and title.",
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

// depLink is one reason for the order.
type depLink struct {
	On    int    `json:"on"`
	Kind  string `json:"kind"` // stacked, declared, recorded, commits, or files
	Guess bool   `json:"guess,omitempty"`
}

// depFacts is what the forge says about one pull request, besides its row of the list.
type depFacts struct {
	body     string
	recorded []int
	commits  []string
	files    []string
}

var dependsRe = regexp.MustCompile(`(?im)^[ \t>*-]*depends on:?[ \t]+#(\d+)`)

// depRows links the open pull requests, and puts each one after those it waits for. facts holds
// what the forge says about each one by number.
func depRows(prs []forge.PRInfo, facts map[int]depFacts) []depRow {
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
			if on == p.Number || !open[on] || slices.Contains(r.Links, depLink{On: on, Kind: kind}) {
				return
			}
			r.Links = append(r.Links, depLink{On: on, Kind: kind})
			if !slices.Contains(r.After, on) {
				r.After = append(r.After, on)
			}
		}
		if on, ok := heads[p.Base]; ok {
			add(on, "stacked")
		}
		for _, m := range dependsRe.FindAllStringSubmatch(facts[p.Number].body, -1) {
			if on, err := strconv.Atoi(m[1]); err == nil {
				add(on, "declared")
			}
		}
		for _, on := range facts[p.Number].recorded {
			add(on, "recorded")
		}
		slices.Sort(r.After)
		rows[p.Number] = r
	}
	guessLinks(prs, facts, rows)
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

// waitsFor tells whether a comes after b, through any number of links.
func waitsFor(rows map[int]depRow, a, b int, seen map[int]bool) bool {
	if seen[a] {
		return false
	}
	seen[a] = true
	return slices.ContainsFunc(rows[a].After, func(on int) bool { return on == b || waitsFor(rows, on, b, seen) })
}

// guessLinks adds the guesses, first those of shared commits. A guess never turns round an
// order that is there already. prs is in the order of the numbers.
func guessLinks(prs []forge.PRInfo, facts map[int]depFacts, rows map[int]depRow) {
	guess := func(later, first int, kind string) {
		if waitsFor(rows, later, first, map[int]bool{}) || waitsFor(rows, first, later, map[int]bool{}) {
			return
		}
		r := rows[later]
		r.Links = append(r.Links, depLink{On: first, Kind: kind, Guess: true})
		r.After = append(r.After, first)
		slices.Sort(r.After)
		rows[later] = r
	}
	for _, a := range prs {
		for _, b := range prs {
			if a.Number != b.Number && a.HeadSHA != "" && a.HeadSHA != b.HeadSHA && slices.Contains(facts[b.Number].commits, a.HeadSHA) {
				guess(b.Number, a.Number, "commits")
			}
		}
	}
	for i, a := range prs {
		changed := map[string]bool{}
		for _, f := range facts[a.Number].files {
			changed[f] = true
		}
		for _, b := range prs[i+1:] {
			if slices.ContainsFunc(facts[b.Number].files, func(f string) bool { return changed[f] }) {
				guess(b.Number, a.Number, "files")
			}
		}
	}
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

// openOrder reads the open pull requests and puts them in merge order. With guess, it reads
// their files and commits too. The code is ExitOK when each read is good.
func openOrder(ctx context.Context, c forge.Client, env Env, guess bool) ([]forge.PRInfo, []depRow, int) {
	rd, ok := c.(forge.Reader)
	if !ok {
		fprintln(env.Stderr, "vcs: this host has no pr list yet")
		return nil, nil, ExitUnavailable
	}
	prs, err := rd.PRList(ctx, forge.ListFilter{State: "open"})
	if err != nil {
		return nil, nil, fail(env, err)
	}
	facts := map[int]depFacts{}
	for _, p := range prs {
		view, err := rd.IssueView(ctx, p.Number)
		if err != nil {
			return nil, nil, fail(env, err)
		}
		f := depFacts{body: view.Body}
		if dl, ok := c.(forge.DependencyLister); ok {
			if f.recorded, err = dl.Dependencies(ctx, p.Number); err != nil {
				return nil, nil, fail(env, err)
			}
		}
		if pc, ok := c.(forge.PRContents); ok && guess {
			if f.commits, err = pc.PRCommits(ctx, p.Number); err != nil {
				return nil, nil, fail(env, err)
			}
			if f.files, err = pc.PRFiles(ctx, p.Number); err != nil {
				return nil, nil, fail(env, err)
			}
		}
		facts[p.Number] = f
	}
	return prs, depRows(prs, facts), ExitOK
}

func depsVerb(ctx context.Context, c forge.Client, env Env, o opts, n int) int {
	_, rows, code := openOrder(ctx, c, env, true)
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
			kind := l.Kind
			if l.Guess {
				kind += "?"
			}
			if !slices.Contains(kinds, kind) {
				kinds = append(kinds, kind)
			}
		}
		fprintf(env.Stdout, "%d\t%s\t%s\t%s\n", r.Number, strings.Join(after, ","), strings.Join(kinds, ","), cleanText(r.Title))
	}
	return ExitOK
}
