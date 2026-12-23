package cli

import (
	"regexp"
	"strings"
	"testing"
)

var shellWord = regexp.MustCompile(`"[^"]*"|\S+`)

// badCommand says what is wrong with one `vcs` line of an example, or "".
func badCommand(line string) string {
	words := shellWord.FindAllString(line, -1)
	if len(words) < 2 || words[0] != "vcs" {
		return ""
	}
	var v Verb
	found, used := false, 0
	for n := min(3, len(words)-1); n > 0 && !found; n-- {
		noun, name := words[1], strings.Join(words[2:n+1], " ")
		v, found = Find(noun, name)
		used = n + 1
	}
	if !found {
		return "no verb for: " + line
	}
	known := v.Usage
	for _, f := range v.Flags {
		known += " " + f.Name
	}
	for _, w := range words[used:] {
		if !strings.HasPrefix(w, "-") || v.Noun == "git" {
			continue
		}
		flag, _, _ := strings.Cut(w, "=")
		if !regexp.MustCompile(regexp.QuoteMeta(flag) + `([^a-z-]|$)`).MatchString(known) {
			return "no flag " + flag + " for: " + line
		}
	}
	return ""
}

func TestLoopCommandsExist(t *testing.T) {
	for _, s := range workLoop {
		for _, line := range append(append([]string{}, s.Dev...), s.Agent...) {
			if bad := badCommand(line); bad != "" {
				t.Error(bad)
			}
		}
	}
}

func TestBadCommandIsFound(t *testing.T) {
	for _, line := range []string{"vcs pr explode 1", "vcs pr watch 1 --forever", "vcs nothing"} {
		if badCommand(line) == "" {
			t.Errorf("%q passed", line)
		}
	}
}

// Each hint names the command of the step that comes next in the loop.
func TestHintsFollowTheLoop(t *testing.T) {
	for _, c := range []struct{ noun, name, outcome, next string }{
		{"issue", "view", OutOK, "vcs git branch create"},
		{"git", "branch", OutOK, "vcs git commit"},
		{"git", "commit", OutOK, "vcs git push"},
		{"git", "push", OutOK, "vcs pr create"},
		{"git", "push", OutOK, "vcs pr watch"},
		{"pr", "watch", OutOK, "vcs pr ready"},
		{"pr", "watch", OutFail, "vcs pr watch"},
		{"pr", "feedback list", OutOK, "vcs git push"},
		{"pr", "ready", OutOK, "vcs pr merge"},
		{"pr", "merge", OutOK, "vcs issue list"},
	} {
		v, ok := Find(c.noun, c.name)
		if !ok || !strings.Contains(v.Hints[c.outcome], c.next) {
			t.Errorf("%s %s (%s): the hint %q does not name %q", c.noun, c.name, c.outcome, v.Hints[c.outcome], c.next)
		}
	}
}

func TestLoopPagesInSite(t *testing.T) {
	files, err := BuildSite("../../docs/Site")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"work-loop.html", "loop-developer.html", "loop-agent.html"} {
		if len(files[p]) == 0 {
			t.Errorf("no page %s", p)
		}
	}
	if !strings.Contains(string(files["work-loop.html"]), "<svg") || !strings.Contains(string(files["loop-agent.html"]), "Monitor") {
		t.Error("the diagram or the Monitor note is not on its page")
	}
}
