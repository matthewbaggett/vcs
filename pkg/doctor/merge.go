package doctor

import (
	"fmt"
	"strings"
)

// mergeCommands are the commands that merge a pull request, each with a call to match.
var mergeCommands = []struct{ name, sample string }{
	{"vcs pr merge", "vcs pr merge 1"},
	{"vcs pr tick --merge", "vcs pr tick --merge"},
	{"mise exec -- vcs pr merge", "mise exec -- vcs pr merge 1"},
	{"mise exec -- vcs pr tick --merge", "mise exec -- vcs pr tick --merge"},
}

// covers is matches, and also follows Claude Code where a pattern with one `*`, at the end and
// after a space, matches the command with no arguments too.
func covers(ruleText, cmd string) bool {
	if matches(ruleText, cmd) {
		return true
	}
	p, ok := bashPattern(ruleText)
	base, found := strings.CutSuffix(p, " *")
	return ok && found && !strings.Contains(base, "*") && base == cmd
}

// broad tells whether a rule in `permissions.allow` is one that auto mode drops: it matches every command, or it
// starts with a wildcard.
func broad(ruleText string) bool {
	p, ok := bashPattern(ruleText)
	return ok && strings.HasPrefix(p, "*")
}

// covering returns the first rule of a list that matches the command.
func covering(list []rule, cmd string, skip func(string) bool) (rule, bool) {
	for _, r := range list {
		if covers(r.text, cmd) && (skip == nil || !skip(r.text)) {
			return r, true
		}
	}
	return rule{}, false
}

// checkMerge reports which permission rule covers each command that merges. A deny rule wins
// over an `ask` rule, and an `ask` rule over an `allow` rule. It changes no settings.
func checkMerge(s *settings) []Result {
	const name = "merge-permission"
	var said, bare []string
	allowed := false
	for _, c := range mergeCommands {
		kind := "deny"
		r, found := covering(s.deny, c.sample, nil)
		if !found {
			kind = "ask"
			r, found = covering(s.ask, c.sample, nil)
		}
		if !found {
			kind = "allow"
			r, found = covering(s.allow, c.sample, broad)
		}
		if !found {
			bare = append(bare, c.name)
			continue
		}
		allowed = allowed || kind == "allow"
		said = append(said, fmt.Sprintf("%s: permissions.%s %s (%s)", c.name, kind, r.text, r.file))
	}
	if len(bare) > 0 {
		rules := make([]string, len(bare))
		for i, c := range bare {
			rules[i] = "Bash(" + c + " *)"
		}
		text := "no permission rule covers " + strings.Join(bare, ", ") + ". Auto mode may refuse a merge. Only the person adds a permission rule, and an agent must not add one for itself. The person can add " + strings.Join(rules, ", ") + " to permissions.ask, and each merge then prompts. Or the person can add the same to permissions.allow, and merges then run with no prompt, while vcs pr merge checks neither CI nor draft state"
		if len(said) > 0 {
			text += ". Covered: " + strings.Join(said, "; ")
		}
		return []Result{warn(name, "%s", text)}
	}
	text := strings.Join(said, "; ") + ". deny blocks a merge, ask prompts the person, and allow runs it with no prompt"
	if allowed {
		text += ". vcs pr merge checks neither CI nor draft state"
		if s.classifyAllShell != "" {
			text += ". autoMode.classifyAllShell in " + s.classifyAllShell + " suspends Bash allow rules in auto mode, so the classifier still decides there"
		}
	}
	return []Result{ok(name, "%s", text)}
}
