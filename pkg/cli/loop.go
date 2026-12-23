package cli

// The work loop: the one source of the example pages and of their diagram. A test checks each
// command of it with the command tree, and each next-step hint with the order of the steps.

import (
	"fmt"
	"html"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/site"
)

// loopStep is one box of the diagram, with the commands of a person and of an agent.
type loopStep struct {
	Title string
	Short string // the text of the box
	Why   string
	Dev   []string
	Agent []string
}

var workLoop = []loopStep{
	{
		Title: "Take an issue", Short: "Take an issue",
		Why:   "Pick one open issue, and read all of it.",
		Dev:   []string{"vcs issue list --state open", "vcs issue view 14"},
		Agent: []string{"vcs issue list --state open --limit 10", "vcs issue view 14"},
	},
	{
		Title: "Make a branch and commit", Short: "Branch and commit",
		Why:   "Each change gets its own branch. The commit runs the checks of the project.",
		Dev:   []string{"vcs git branch create fix/retry", "git add client.go", `vcs git commit -m "Retry a failed call"`},
		Agent: []string{"vcs git branch create fix/retry", "git add client.go", `vcs git commit -m "Retry a failed call"`},
	},
	{
		Title: "Push and open a draft pull request", Short: "Push, draft PR",
		Why:   "Open the draft at the first push, so that CI starts early.",
		Dev:   []string{"vcs git push -u origin fix/retry", `vcs pr create "Retry a failed call" --head fix/retry --body-file body.md --draft`},
		Agent: []string{"vcs git push -u origin fix/retry", `vcs pr create "Retry a failed call" --head fix/retry --body-file body.md --draft --trace fix:pr`},
	},
	{
		Title: "Watch the checks", Short: "Watch the checks",
		Why:   "The watch prints a line for each change, and ends when the checks and the merge state settle.",
		Dev:   []string{"vcs pr watch 13"},
		Agent: []string{"vcs pr watch 13"},
	},
	{
		Title: "Fix a red check or answer the feedback", Short: "Fix and answer",
		Why:   "Read the log or the comment, change the code, push, and watch again.",
		Dev:   []string{"vcs ci log 902 --tail 80", "vcs pr feedback list --pr 13", `vcs git commit -m "Handle the timeout"`, "vcs git push"},
		Agent: []string{"vcs ci log 902 --tail 80", "vcs pr feedback list --pr 13 --new", `vcs git commit -m "Handle the timeout"`, "vcs git push", "vcs comment add 13 --body-file reply.md"},
	},
	{
		Title: "Mark it ready, merge, take the next issue", Short: "Ready and merge",
		Why:   "Merge only after the owner agrees. Then start the loop again.",
		Dev:   []string{"vcs pr ready 13", "vcs pr merge 13", "vcs issue list --state open"},
		Agent: []string{"vcs pr ready 13", "vcs pr status 13 --header", "vcs pr merge 13", "vcs issue list --state open"},
	},
}

// loopDocs gives the three pages of the loop.
func loopDocs() []site.Doc {
	return []site.Doc{
		{Slug: "work-loop", Markdown: loopPage()},
		{Slug: "loop-developer", Markdown: examplePage("The loop for a developer",
			"A person runs each command and reads the result.",
			func(s loopStep) []string { return s.Dev }, developerNotes)},
		{Slug: "loop-agent", Markdown: examplePage("The loop for an agent",
			"An agent runs the same loop. It reads the `vcs: next:` line after each run, and it does not wait in the foreground.",
			func(s loopStep) []string { return s.Agent }, agentNotes)},
	}
}

var developerNotes = map[int]string{
	3: "Leave the watch in its own terminal. Exit code 0 means green and clean, 1 means a red check, and 2 means a conflict.",
	4: "After the push, go back to step 4.",
}

var agentNotes = map[int]string{
	3: "Run the watch under the Monitor tool of Claude Code, or under a tool like it. Each line that the watch prints then reaches the agent as a notice, and the agent works on other steps in the meantime. Do not run it in the foreground, and do not poll.",
	4: "Run one commit in each call, and read its whole result. After the push, start the watch of step 4 again.",
	5: "The agent asks the owner before the merge. It does not take silence as a yes.",
}

func loopPage() string {
	var b strings.Builder
	b.WriteString("# The work loop\n\nWork with `vcs` is a cycle. A red check or a review sends you back to the push. A merge sends you to the next issue.\n\n")
	b.WriteString("<figure>\n" + loopDiagram() + "\n<figcaption>A red check or feedback goes back to the push of step 3. After the merge, take the next issue.</figcaption>\n</figure>\n\n")
	b.WriteString("| Step | Why |\n|---|---|\n")
	for i, s := range workLoop {
		fmt.Fprintf(&b, "| %d. %s | %s |\n", i+1, s.Title, s.Why)
	}
	b.WriteString("\nSee [the loop for a developer](loop-developer.md) and [the loop for an agent](loop-agent.md).\n")
	return b.String()
}

func examplePage(title, lead string, commands func(loopStep) []string, notes map[int]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s The numbers, the names, and the files are made up. See [the work loop](work-loop.md).\n", title, lead)
	for i, s := range workLoop {
		fmt.Fprintf(&b, "\n## %d. %s\n\n%s\n\n```bash\n%s\n```\n", i+1, s.Title, s.Why, strings.Join(commands(s), "\n"))
		if n := notes[i]; n != "" {
			fmt.Fprintf(&b, "\n%s\n", n)
		}
	}
	return b.String()
}

// The boxes of the diagram run clockwise: three along the top, then three back along the bottom.
var loopBoxes = [6][2]int{{10, 20}, {250, 20}, {490, 20}, {490, 180}, {250, 180}, {10, 180}}

func loopDiagram() string {
	const w, h = 190, 56
	var b strings.Builder
	b.WriteString(`<svg viewBox="0 0 690 256" role="img" aria-label="The work loop as a cycle of six steps. Step 5 goes back to step 3, and step 6 goes on to step 1.">`)
	b.WriteString(`<defs><marker id="loop" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L10 5L0 10z" fill="currentColor"/></marker></defs>`)
	b.WriteString(`<g fill="none" stroke="currentColor" stroke-width="1.5" marker-end="url(#loop)">`)
	b.WriteString(`<path d="M200 48L250 48"/><path d="M440 48L490 48"/><path d="M585 76L585 180"/><path d="M490 208L440 208"/><path d="M250 208L200 208"/><path d="M105 180L105 76"/>`)
	b.WriteString(`<path d="M400 180L510 76" stroke-dasharray="6 4"/>`)
	b.WriteString(`</g><g fill="none" stroke="currentColor" stroke-width="1.5">`)
	for _, p := range loopBoxes {
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="6"/>`, p[0], p[1], w, h)
	}
	b.WriteString(`</g><g text-anchor="middle" fill="currentColor" font-size="15">`)
	for i, s := range workLoop {
		p := loopBoxes[i]
		fmt.Fprintf(&b, `<text x="%d" y="%d">%d. %s</text>`, p[0]+w/2, p[1]+h/2+5, i+1, html.EscapeString(s.Short))
	}
	b.WriteString(`<text x="385" y="125">red or feedback</text></g></svg>`)
	return b.String()
}
