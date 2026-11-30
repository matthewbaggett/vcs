package scenario

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// NoChange is what Changes returns when the report equals its baseline.
const NoChange = "No change.\n"

// Report renders the results as Markdown. Each step has a heading, its exit code, and its
// output. A report with a baseline starts with the changes from it.
func Report(results []Result, baseline string) string {
	var b strings.Builder
	b.WriteString("# Behaviour report of vcs\n\n")
	b.WriteString("The report runs each offline verb on a fixed scenario. Paste the changes and the summary in a pull request, and attach the whole file for the output of each step.\n\n")
	if baseline != "" {
		b.WriteString("## Changes from the baseline\n\n")
		b.WriteString(Changes(baseline, results))
		b.WriteString("\n")
	}
	b.WriteString(Body(results))
	return b.String()
}

// Body renders the summary table and the steps. A baseline file holds the body under the same
// headings as a report.
func Body(results []Result) string {
	var b strings.Builder
	b.WriteString("## Summary\n\n| Step | Command | Exit |\n|---|---|---|\n")
	for _, r := range results {
		fmt.Fprintf(&b, "| %s | `%s` | %d |\n", r.Title, r.Display(), r.Code)
	}
	b.WriteString("\n## Steps\n\n")
	for _, r := range results {
		fmt.Fprintf(&b, "### %s\n\nCommand: `%s`\n\nExit code: %d\n\n", r.Title, r.Display(), r.Code)
		if r.Stdin != "" {
			fmt.Fprintf(&b, "Standard input: `%s`\n\n", strings.TrimSpace(r.Stdin))
		}
		out, errs := strings.TrimRight(r.Stdout, "\n"), strings.TrimRight(r.Stderr, "\n")
		if out == "" && errs == "" {
			continue
		}
		b.WriteString("```text\n")
		if out != "" {
			b.WriteString("stdout:\n" + out + "\n")
		}
		if errs != "" {
			b.WriteString("stderr:\n" + errs + "\n")
		}
		b.WriteString("```\n\n")
	}
	return b.String()
}

// section is one step as a report file holds it.
type section struct {
	title, text string
	code        int
}

var codeLine = regexp.MustCompile(`(?m)^Exit code: (\d+)$`)

// sections splits the steps part of a report into its steps, in order.
func sections(doc string) []section {
	_, doc, _ = strings.Cut(doc, "## Steps\n")
	var out []section
	for _, part := range strings.Split("\n"+doc, "\n### ")[1:] {
		title, text, _ := strings.Cut(part, "\n")
		s := section{title: strings.TrimSpace(title), text: strings.TrimSpace(text)}
		if m := codeLine.FindStringSubmatch(text); m != nil {
			s.code, _ = strconv.Atoi(m[1])
		}
		out = append(out, s)
	}
	return out
}

// Changes compares a baseline report with the new steps, and lists each difference: a new step,
// a removed step, a changed exit code, and changed output. It says so when nothing changed.
func Changes(baseline string, results []Result) string {
	now := sections(Body(results))
	was := map[string]section{}
	var order []string
	for _, s := range sections(baseline) {
		was[s.title] = s
		order = append(order, s.title)
	}
	var lines []string
	seen := map[string]bool{}
	for _, n := range now {
		seen[n.title] = true
		old, found := was[n.title]
		switch {
		case !found:
			lines = append(lines, fmt.Sprintf("- New step: %s (exit code %d)", n.title, n.code))
		case old.code != n.code:
			lines = append(lines, fmt.Sprintf("- Changed exit code: %s (%d to %d)", n.title, old.code, n.code))
		case old.text != n.text:
			lines = append(lines, fmt.Sprintf("- Changed output: %s", n.title))
		}
	}
	for _, t := range order {
		if !seen[t] {
			lines = append(lines, fmt.Sprintf("- Removed step: %s", t))
		}
	}
	if len(lines) == 0 {
		return NoChange
	}
	return strings.Join(lines, "\n") + "\n"
}
