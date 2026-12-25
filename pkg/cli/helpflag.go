package cli

import (
	"slices"
	"strings"
)

// gitValue holds the flags of each git verb that take the next argument as their value. A -h
// there is a value, such as a commit message, and not a call for help.
var gitValue = map[string]struct {
	short string   // the letters of the short flags
	long  []string // the long flags
}{
	"commit": {"mFcCt", []string{"--message", "--file", "--reuse-message", "--reedit-message", "--template", "--trailer", "--author", "--date", "--fixup", "--squash", "--cleanup", "--pathspec-from-file"}},
	"push":   {"o", []string{"--push-option", "--repo", "--receive-pack", "--exec"}},
	"merge":  {"mFsX", []string{"--message", "--file", "--strategy", "--strategy-option", "--into-name", "--cleanup"}},
	"rebase": {"xsX", []string{"--onto", "--exec", "--strategy", "--strategy-option"}},
	"stash":  {"m", []string{"--message"}},
}

func isHelpFlag(a string) bool { return a == "--help" || a == "-h" }

// helpRequest tells whether a command line asks for help with --help or -h. It returns the
// words that `vcs help` takes for the same page. lexi, alex, and vale keep their own flags.
func helpRequest(args []string) ([]string, bool) {
	var words []string
	found := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(words) > 0 {
			switch words[0] {
			case "lexi", "alex", "vale":
				return nil, false
			case "git":
				return gitHelpRequest(args[i:])
			}
		}
		switch {
		case isHelpFlag(a):
			found = true
		case a == "-o":
			i++
		case strings.HasPrefix(a, "--"):
			name, _, hasVal := strings.Cut(a[2:], "=")
			// pr watch takes --status with no value, as in parse.
			bare := name == "status" && i+1 < len(args) && strings.HasPrefix(args[i+1], "-")
			if valued[name] && !hasVal && !bare {
				i++
			}
		default:
			words = append(words, a)
		}
	}
	if !found {
		return nil, false
	}
	return helpWords(words), true
}

// gitHelpRequest reads the arguments that follow `vcs git`. vcs answers the help flag itself:
// `git <verb> --help` opens a manual page in a pager, which stops an agent, and that page does
// not tell what the checked verb refuses.
func gitHelpRequest(args []string) ([]string, bool) {
	if len(args) >= 2 && args[0] == "-C" {
		args = args[2:]
	}
	if len(args) == 0 {
		return nil, false
	}
	if isHelpFlag(args[0]) {
		return []string{"git"}, true
	}
	verb := args[0]
	flags := gitValue[verb]
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--": // Each argument after this one is a path.
			return nil, false
		case isHelpFlag(a):
			return []string{"git", verb}, true
		case slices.Contains(flags.long, a):
			i++
		case len(a) > 1 && a[0] == '-' && a[1] != '-':
			// Git joins short flags, as in -am. The value is the rest, else the next argument.
			if j := strings.IndexAny(a[1:], flags.short); j >= 0 && j == len(a)-2 {
				i++
			}
		}
	}
	return nil, false
}

// helpWords cuts the words of a command line down to the noun and the verb.
func helpWords(words []string) []string {
	// `vcs help pr --help` asks for the page that `vcs help pr` shows.
	if len(words) > 1 && words[0] == "help" {
		words = words[1:]
	}
	if len(words) < 2 {
		return words
	}
	// A noun with no verb, such as attach, takes its other words as arguments. subscribe has
	// verbs of its own too, so a named verb wins.
	if _, ok := Find(words[0], words[1]); !ok && nounAlone(words[0]) {
		return words[:1]
	}
	// ci artifact get and pr feedback list have a two-word verb.
	if len(words) > 2 {
		if _, ok := Find(words[0], words[1]+" "+words[2]); ok {
			return words[:3]
		}
	}
	return words[:2]
}
