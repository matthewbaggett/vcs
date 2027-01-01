package cli

import (
	"reflect"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
	"git.grey.ooo/packages/vcs/pkg/forge/gitea"
	"git.grey.ooo/packages/vcs/pkg/forge/github"
)

// The command pages say which forge supports each verb. The answer comes from the drivers: a verb
// works on a forge when its driver has the interfaces that the verb asks for.

// drivers are the drivers, in the order of the columns of a page.
var drivers = []struct {
	name string
	kind reflect.Type
}{
	{"Forgejo", reflect.TypeOf((*forgejo.Client)(nil))},
	{"Gitea", reflect.TypeOf((*gitea.Client)(nil))},
	{"GitHub", reflect.TypeOf((*github.Client)(nil))},
}

func need[T any]() reflect.Type { return reflect.TypeOf((*T)(nil)).Elem() }

// verbNeeds names the optional interfaces of each verb. A key is a verb, or a noun for each of its
// verbs. A verb with no entry uses only what every driver has.
var verbNeeds = map[string][]reflect.Type{
	"ci graph":          {need[forge.RunDescriber]()},
	"ci dispatch":       {need[forge.WorkflowRunner]()},
	"subscribe wait":    {need[forge.FeedbackReader](), need[forge.EventReader](), need[forge.Reader]()},
	"comment list":      {need[forge.CommentManager]()},
	"comment edit":      {need[forge.CommentManager]()},
	"comment delete":    {need[forge.CommentManager]()},
	"comment reply":     {need[forge.ThreadReplier]()},
	"thread":            {need[forge.ThreadManager]()},
	"issue edit":        {need[forge.IssueEditor]()},
	"issue list":        {need[forge.Reader]()},
	"issue view":        {need[forge.Reader]()},
	"issue newer":       {need[forge.Newer]()},
	"issue top":         {need[forge.Newer]()},
	"issue timeline":    {need[forge.Timeliner]()},
	"label":             {need[forge.LabelManager]()},
	"milestone":         {need[forge.MilestoneManager]()},
	"package":           {need[forge.PackageManager]()},
	"pr close":          {need[forge.PRStateChanger]()},
	"pr draft":          {need[forge.PRStateChanger]()},
	"pr rebase":         {need[forge.PRStateChanger]()},
	"pr edit":           {need[forge.PREditor]()},
	"pr events":         {need[forge.FeedbackReader](), need[forge.EventReader]()},
	"pr feedback":       {need[forge.FeedbackReader]()},
	"pr heal":           {need[forge.LabelManager](), need[forge.IssueEditor](), need[forge.Reader]()},
	"pr list":           {need[forge.Reader]()},
	"pr deps":           {need[forge.Reader]()},
	"pr waiting":        {need[forge.Reader]()},
	"pr merge":          {need[forge.PRMerger]()},
	"pr review":         {need[forge.Reviewer]()},
	"pr statuses":       {need[forge.StatusLister]()},
	"pr tick":           {need[forge.Reader]()},
	"protection list":   {need[forge.ProtectionLister]()},
	"release":           {need[forge.ReleaseManager]()},
	"runners list":      {need[forge.RunnerLister]()},
	"secret":            {need[forge.SecretManager]()},
	"time":              {need[forge.TimeTracker]()},
	"workflow dispatch": {need[forge.WorkflowDispatcher]()},
}

// supportLimits are the limits that no interface shows: the forges that answer no, and a note.
var supportLimits = map[string]struct {
	cells map[string]string
	note  string
}{
	"attach":        {cells: map[string]string{"GitHub": "no"}, note: "GitHub has no public route for a file on an issue."},
	"pr rebase":     {cells: map[string]string{"GitHub": "no"}, note: "The rebase box is a part of a Renovate pull request on Forgejo."},
	"ci jobs":       {note: "Forgejo 15 has no job list, and the verb exits 69 there."},
	"ci artifacts":  {note: "An older Forgejo server has no artifact route, and the verb exits 69 there."},
	"ci rerun":      {note: "Forgejo needs a web session, because it has no API route for a rerun. Gitea takes a token."},
	"board add":     {cells: map[string]string{"Gitea": "not tested"}, note: "Forgejo and Gitea need a web session for this. The live suite has none."},
	"board move":    {cells: map[string]string{"Gitea": "not tested"}, note: "Forgejo and Gitea need a web session for this. The live suite has none."},
	"comment reply": {note: "Gitea replies from 1.27, and only on an open pull request. An older server exits 69."},
	"stopwatch":     {note: "On a forge with no timer, `vcs` keeps the timer on this machine."},
}

// localNouns are the verbs that work the same with no forge at all, so their pages say nothing.
var localNouns = map[string]bool{
	"git": true, "guard": true, "check": true, "hooks": true, "doctor": true, "docs": true,
	"site": true, "help": true, "version": true, "lint": true, "lexi": true, "alex": true,
	"vale": true, "update": true, "watcher": true,
}

// forgeSupport writes the forge table of one verb, or nothing for a verb that needs no forge.
func forgeSupport(v Verb) string {
	// The list of subscriptions is on this machine.
	if localNouns[v.Noun] || v.Noun == "unsubscribe" || (v.Noun == "subscribe" && v.Name != "wait") {
		return ""
	}
	needs, ok := verbNeeds[v.Key()]
	if !ok {
		needs = verbNeeds[v.Noun]
		if pr, found := strings.CutPrefix(v.Key(), "pr feedback "); found && pr != "" {
			needs = verbNeeds["pr feedback"]
		}
	}
	limit, ok := supportLimits[v.Key()]
	if !ok {
		limit = supportLimits[v.Noun]
	}
	var head, rule, row []string
	lacks := false
	for _, d := range drivers {
		cell := "yes"
		for _, n := range needs {
			if !d.kind.Implements(n) {
				cell = "no"
			}
		}
		if c := limit.cells[d.name]; c != "" && cell == "yes" {
			cell = c
		}
		lacks = lacks || cell == "no"
		head, rule, row = append(head, d.name), append(rule, "---"), append(row, cell)
	}
	out := "## Forges\n\n| " + strings.Join(head, " | ") + " |\n|" + strings.Join(rule, "|") + "|\n| " + strings.Join(row, " | ") + " |\n\n"
	if lacks {
		out += "A forge with `no` exits 69.\n\n"
	}
	if limit.note != "" {
		out += limit.note + "\n\n"
	}
	return out
}
