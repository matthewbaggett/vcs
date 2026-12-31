package toolguard

import (
	"regexp"
	"slices"
	"strings"
)

// A direct tea, gt, or fj write skips the lint that vcs forces. This file finds such a write,
// and the text of a vcs or Forgejo script call.

type text struct{ kind, value string }

type calls struct {
	what, use string // the first direct write, and the command that replaces it
	lint      bool   // a tea or gt command that still carries text
	texts     []text
}

func (c *calls) deny(what, use string) {
	if c.what == "" {
		c.what, c.use = what, use
	}
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(s) }

var (
	teaSkip    = re(`^(?:-r|--repo|-R|--remote|-l|--login|-o|--output)$`)
	gtSkip     = re(`^(?:-R|--repo|--remote|--host|--user|--jq)$`)
	teaAPISkip = re(`^(?:--header|-H|--output|-o|--login|-l|--repo|-r|--remote|-R)$`)
	gtAPISkip  = re(`^(?:--header|-H|--repo|-R|--remote|--host|--user|--jq|-q|--template|-t)$`)
	fjSkip     = re(`^(?:-H|--host|-C|--cwd|-R|--remote|--style)$`)
	vcsSkip    = re(`^(?:-C|--cwd|-R|--repo|--remote|-H|--host)$`)
	noSkip     = re(`^$`)
	scriptRe   = re(`^(?:forgejo|vcs)-(\w+)\.sh$`)
	scriptPath = re(`(?:^|/)((?:forgejo|vcs)-\w+\.sh)$`)

	teaIssues     = re(`^(?:issues?|i)$`)
	teaPulls      = re(`^(?:pulls?|pr)$`)
	teaComments   = re(`^(?:comments?|c)$`)
	teaLabels     = re(`^labels?$`)
	teaMilestones = re(`^(?:milestones?|ms)$`)
	teaTimes      = re(`^(?:times?|t)$`)

	apiMethodEq = re(`^(?:--method=|-X)(.*)$`)
	apiBodyRe   = re(`^(?:--(?:field|Field|data|raw-field|input)=|-[fFd].)`)
	apiAssets   = re(`/(?:assets|attachments)(?:[/?]|$)`)
	apiDispatch = re(`/actions/workflows/[^/]+/dispatches`)

	textFlagEq = re(`(?s)^--(body-file|title|desc|body)=(.*)$`)
	textFlag   = re(`^--(?:body-file|title|desc|body)$`)
	valuedFlag = re(`^--(?:body-file|title|desc|base|head|repo|milestone|due|method|add|rm|add-label|rm-label|state)$`)
)

// verbOf returns the first word that is not a flag, and the words after it. A flag that skip
// matches takes the word after it.
func verbOf(skip *regexp.Regexp, args []string) (string, []string, bool) {
	for len(args) > 0 {
		x := args[0]
		args = args[1:]
		if strings.HasPrefix(x, "-") {
			if !strings.Contains(x, "=") && skip.MatchString(x) && len(args) > 0 {
				args = args[1:]
			}
			continue
		}
		return x, args, true
	}
	return "", nil, false
}

func oneOf(v string, names ...string) bool { return slices.Contains(names, v) }

func (c *calls) tea(a []string) {
	for len(a) > 0 && strings.HasPrefix(a[0], "-") {
		a = a[1:]
	}
	if len(a) == 0 {
		return
	}
	ent, a := a[0], a[1:]
	if ent == "api" {
		c.api("tea", teaAPISkip, a)
		return
	}
	v, rest, _ := verbOf(teaSkip, a)
	w := strings.TrimSuffix("tea "+ent+" "+v, " ")
	switch {
	case teaIssues.MatchString(ent):
		if oneOf(v, "create", "c") {
			c.deny(w, "vcs issue create <title> --body-file <file>")
		}
		if oneOf(v, "edit", "e") {
			c.deny(w, "vcs issue edit <n> [--title <title>] [--milestone <title|none>] [--body-file <file>] [--add-label <a,b>] [--rm-label <a,b>]")
		}
		if v == "close" {
			c.deny(w, "vcs issue edit <n> --state closed")
		}
	case teaPulls.MatchString(ent):
		if oneOf(v, "create", "c") {
			c.deny(w, "vcs pr create <title> --head <branch> --body-file <file> [--draft]")
		}
		if oneOf(v, "edit", "e") {
			c.deny(w, "vcs pr edit <n> [--title <title>] [--body-file <file>], vcs pr ready <n>, or vcs pr draft <n>")
		}
		if v == "close" {
			c.deny(w, "vcs pr close <n>")
		}
		if oneOf(v, "merge", "m") {
			c.deny(w, "vcs pr merge <n> [--method <m>] [--delete-branch]")
		}
		c.lint = c.lint || oneOf(v, "approve", "lgtm", "a", "reject", "reply", "review")
	case teaComments.MatchString(ent):
		if oneOf(v, "", "list", "ls") {
			return
		}
		if oneOf(v, "edit", "e") {
			c.deny(w, "vcs comment edit <comment-id> --body-file <file>")
		}
		if oneOf(v, "delete", "rm") {
			c.deny(w, "vcs comment delete <comment-id>")
		}
		c.deny(w, "vcs comment add <n> --body-file <file> (it works for an issue and for a pull request)")
	case teaLabels.MatchString(ent):
		if oneOf(v, "create", "c") {
			c.deny(w, "vcs label create <name> <color> [--desc <text>]")
		}
		if v == "update" {
			c.deny(w, "vcs label rename <id> <name>")
		}
	case teaMilestones.MatchString(ent):
		if oneOf(v, "create", "c") {
			c.deny(w, "vcs milestone create <title> [--due <date>] [--desc <text>]")
		}
		if oneOf(v, "issues", "i") {
			if v2, _, ok := verbOf(teaSkip, rest); ok && oneOf(v2, "add", "a", "remove", "r") {
				c.deny(w+" "+v2, "vcs issue edit <n> --milestone <title|none>")
			}
		}
	case teaTimes.MatchString(ent):
		if oneOf(v, "add", "a") {
			c.deny(w, "vcs time add <n> <duration>")
		}
	}
}

// gt reads a call of the gt client, which replaces tea. A global flag can stand before the noun.
func (c *calls) gt(a []string) {
	ent, a, ok := verbOf(gtSkip, a)
	if !ok {
		return
	}
	if ent == "api" {
		c.api("gt", gtAPISkip, a)
		return
	}
	v, rest, _ := verbOf(gtSkip, a)
	w := strings.TrimSuffix("gt "+ent+" "+v, " ")
	switch {
	case teaIssues.MatchString(ent):
		if oneOf(v, "create", "new") {
			c.deny(w, "vcs issue create <title> --body-file <file>")
		}
		if v == "edit" {
			c.deny(w, "vcs issue edit <n> [--title <title>] [--milestone <title|none>] [--body-file <file>] [--add-label <a,b>] [--rm-label <a,b>]")
		}
		if v == "close" {
			c.deny(w, "vcs issue edit <n> --state closed")
		}
		if v == "comment" {
			c.gtComment(w, rest)
		}
		c.lint = c.lint || v == "reopen"
	case teaPulls.MatchString(ent):
		if oneOf(v, "create", "new") {
			c.deny(w, "vcs pr create <title> --head <branch> --body-file <file> [--draft]")
		}
		if oneOf(v, "edit", "ready") {
			c.deny(w, "vcs pr edit <n> [--title <title>] [--body-file <file>], vcs pr ready <n>, or vcs pr draft <n>")
		}
		if v == "close" {
			c.deny(w, "vcs pr close <n>")
		}
		if v == "merge" {
			c.deny(w, "vcs pr merge <n> [--method <m>] [--delete-branch]")
		}
		if v == "comment" {
			c.gtComment(w, rest)
		}
		c.lint = c.lint || oneOf(v, "review", "reopen")
	case teaLabels.MatchString(ent):
		if oneOf(v, "create", "new", "import") {
			c.deny(w, "vcs label create <name> <color> [--desc <text>]")
		}
		if v == "edit" {
			c.deny(w, "vcs label rename <id> <name>")
		}
	case teaMilestones.MatchString(ent):
		if oneOf(v, "create", "new") {
			c.deny(w, "vcs milestone create <title> [--due <date>] [--desc <text>]")
		}
		if oneOf(v, "issue", "issues") {
			if v2, _, ok := verbOf(gtSkip, rest); ok && oneOf(v2, "add", "remove", "rm") {
				c.deny(w+" "+v2, "vcs issue edit <n> --milestone <title|none>")
			}
		}
	case teaTimes.MatchString(ent):
		if oneOf(v, "create", "add", "log") {
			c.deny(w, "vcs time add <n> <duration>")
		}
	}
}

// gtComment reads the words after gt issue comment or gt pr comment. A word that is not a
// known verb is the number of the thread that gets a new comment.
func (c *calls) gtComment(w string, a []string) {
	v, _, ok := verbOf(gtSkip, a)
	switch {
	case !ok || oneOf(v, "list", "ls", "view", "attachment"):
	case v == "edit":
		c.deny(w+" "+v, "vcs comment edit <comment-id> --body-file <file>")
	case oneOf(v, "delete", "rm"):
		c.deny(w+" "+v, "vcs comment delete <comment-id>")
	default:
		c.deny(w, "vcs comment add <n> --body-file <file> (it works for an issue and for a pull request)")
	}
}

// api refuses a tea api or gt api write to a tracker object. A GET passes. A flag that skip
// matches takes the word after it.
func (c *calls) api(tool string, skip *regexp.Regexp, a []string) {
	method, ep, body := "", "", false
	for len(a) > 0 {
		x := a[0]
		a = a[1:]
		next := func() string {
			if len(a) == 0 {
				return ""
			}
			n := a[0]
			a = a[1:]
			return n
		}
		if m := apiMethodEq.FindStringSubmatch(x); m != nil && x != "-X" {
			method = m[1]
			continue
		}
		switch {
		case x == "--method" || x == "-X":
			method = next()
		case apiBodyRe.MatchString(x):
			body = true
		case oneOf(x, "--field", "--Field", "--data", "--raw-field", "--input", "-f", "-F", "-d"):
			body = true
			next()
		case skip.MatchString(x):
			next()
		case strings.HasPrefix(x, "-"):
		case ep == "":
			ep = x
		}
	}
	if method == "" {
		method = "GET"
		if body {
			method = "POST"
		}
	}
	method = strings.ToUpper(method)
	if !writeRe.MatchString(method) || ep == "" || apiAssets.MatchString(ep) || apiDispatch.MatchString(ep) {
		return
	}
	for _, r := range []struct{ part, use string }{
		{"/actions/secrets", "vcs secret set or vcs secret delete (the value comes from a file, stdin, or the environment, never from an argument)"},
		{"/comments", "vcs comment add, vcs comment edit, or vcs comment delete"},
		{"/labels", "vcs label create or vcs label rename (a label of the repo), or vcs issue edit --add-label (a label on an issue)"},
		{"/milestones", "vcs milestone create, or vcs issue edit --milestone"},
		{"/times", "vcs time add"},
		{"/pulls", "vcs pr create, edit, ready, draft, merge, or close"},
		{"/issues", "vcs issue create or vcs issue edit"},
	} {
		if re(r.part + `(?:[/?]|$)`).MatchString(ep) {
			c.deny(tool+" api -X "+method+" "+ep, r.use)
			return
		}
	}
}

func (c *calls) fj(a []string) {
	grp, r, ok := verbOf(fjSkip, a)
	if !ok {
		return
	}
	v, rest, _ := verbOf(fjSkip, r)
	w := strings.TrimSuffix("fj "+grp+" "+v, " ")
	sub := func(name string) bool { return slices.Contains(rest, name) }
	switch {
	case grp == "issue":
		switch v {
		case "create":
			c.deny(w, "vcs issue create <title> --body-file <file>")
		case "comment":
			c.deny(w, "vcs comment add <n> --body-file <file>")
		case "close":
			c.deny(w, "vcs issue edit <n> --state closed")
		case "edit":
			if sub("comment") {
				c.deny(w+" comment", "vcs comment edit <comment-id> --body-file <file>")
			}
			if sub("labels") {
				c.deny(w+" labels", "vcs issue edit <n> --add-label <a,b> --rm-label <a,b>")
			}
			c.deny(w, "vcs issue edit <n> [--title <title>] [--body-file <file>]")
		}
	case grp == "pr":
		switch v {
		case "create":
			c.deny(w, "vcs pr create <title> --head <branch> --body-file <file> [--draft]")
		case "comment":
			c.deny(w, "vcs comment add <n> --body-file <file>")
		case "close":
			c.deny(w, "vcs pr close <n>")
		case "merge":
			c.deny(w, "vcs pr merge <n> [--method <m>] [--delete-branch]")
		case "edit":
			if sub("comment") {
				c.deny(w+" comment", "vcs comment edit <comment-id> --body-file <file>")
			}
			if sub("labels") {
				c.deny(w+" labels", "vcs issue edit <n> --add-label <a,b> --rm-label <a,b> (a pull request takes labels as an issue does)")
			}
			c.deny(w, "vcs pr edit <n> [--title <title>] [--body-file <file>]")
		}
	case grp == "repo" && v == "labels":
		if sub("create") {
			c.deny(w+" create", "vcs label create <name> <color> [--desc <text>]")
		}
		if sub("edit") {
			c.deny(w+" edit", "vcs label rename <id> <name>")
		}
	}
}

// script reads a call of a forgejo-*.sh or vcs-*.sh script.
func (c *calls) script(name string, t []string) {
	m := scriptRe.FindStringSubmatch(name)
	v, rest, ok := verbOf(noSkip, t)
	if m != nil && ok {
		c.textsOf(m[1], v, rest)
	}
}

// vcs reads a call of the binary. It maps to the script that it replaces.
func (c *calls) vcs(a []string) {
	noun, r, ok := verbOf(vcsSkip, a)
	if !ok {
		return
	}
	v, rest, ok := verbOf(vcsSkip, r)
	if !ok {
		return
	}
	switch {
	case oneOf(noun, "issue", "pr", "label", "milestone"):
		c.textsOf(noun, v, rest)
	case noun == "comment" && oneOf(v, "add", "edit"):
		c.textsOf("comment", "edit", rest)
	}
}

func (c *calls) textsOf(sc, v string, rest []string) {
	issueOrPR := oneOf(sc, "issue", "pr")
	texty := (issueOrPR && oneOf(v, "create", "edit", "comment")) || (sc == "comment" && v == "edit") || (oneOf(sc, "label", "milestone") && v == "create")
	if !texty {
		return
	}
	comment := (issueOrPR && v == "comment") || sc == "comment"
	title := "title"
	if sc == "pr" {
		title = "ptitle"
	}
	pos := 0
	for len(rest) > 0 {
		x := rest[0]
		rest = rest[1:]
		val, has := "", false
		switch m := textFlagEq.FindStringSubmatch(x); {
		case m != nil:
			x, val, has = "--"+m[1], m[2], true
		case textFlag.MatchString(x):
			if len(rest) > 0 {
				val, has, rest = rest[0], true, rest[1:]
			}
		case valuedFlag.MatchString(x):
			if len(rest) > 0 {
				rest = rest[1:]
			}
			continue
		case strings.HasPrefix(x, "-"):
			continue
		default:
			// The first positional word of a create is the title, except a label name.
			if pos == 0 && v == "create" && oneOf(sc, "issue", "pr", "milestone") {
				c.texts = append(c.texts, text{title, x})
			}
			pos++
			continue
		}
		if !has {
			continue
		}
		switch x {
		case "--title":
			c.texts = append(c.texts, text{title, val})
		case "--desc":
			c.texts = append(c.texts, text{"desc", val})
		case "--body-file":
			kind := "file"
			if comment {
				kind = "cfile"
			}
			c.texts = append(c.texts, text{kind, val})
		case "--body":
			c.texts = append(c.texts, text{"ibody", val})
		}
	}
}

// check finds each command word of a command, and reads the tracker calls.
func (c *calls) check(s string) {
	for _, seg := range segments(s) {
		for _, in := range inner(seg) {
			c.check(in)
		}
		raw, t := words(seg)
		i := commandWord(t)
		if i >= len(t) {
			continue
		}
		b := base(t[i])
		if shellRe.MatchString(b) {
			// bash <script> args runs a script. Anything else is -c <text>.
			k := i + 1
			for k < len(t) && strings.HasPrefix(t[k], "-") {
				k++
			}
			if k < len(t) && b != "eval" {
				if m := scriptPath.FindStringSubmatch(t[k]); m != nil {
					c.script(m[1], t[k+1:])
					continue
				}
			}
			for _, r := range raw[i+1:] {
				c.check(unquote(r))
			}
			continue
		}
		switch {
		case b == "tea":
			c.tea(t[i+1:])
		case b == "gt":
			c.gt(t[i+1:])
		case b == "fj":
			c.fj(t[i+1:])
		case b == "vcs":
			c.vcs(t[i+1:])
		case scriptRe.MatchString(b):
			c.script(b, t[i+1:])
		}
	}
}
