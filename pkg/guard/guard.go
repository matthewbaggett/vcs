// Package guard holds the version control rules of hooks/vcs-guard.sh as Go checks. Each check
// returns the reasons it refuses, or nothing.
package guard

import (
	"regexp"
	"strings"
)

// description is the part after the slash. One hyphen or one dot joins two words, so it has no
// leading, trailing, or double dot.
const description = `[a-z0-9]+([-.][a-z0-9]+)*`

var (
	typeRe    = regexp.MustCompile(`^(feature|fix|docs|chore|refactor|test|ci|perf|build|revert)/` + description + `$`)
	shapeRe   = regexp.MustCompile(`^[a-z0-9]+/` + description + `$`)
	creditRe  = regexp.MustCompile(`(?im)^\s*(co-authored-by:.*(claude|anthropic|copilot|gpt|openai|gemini|\bai\b|noreply@anthropic\.com)|.*generated with \[?claude|.*🤖)`)
	protected = map[string]bool{"main": true, "master": true}
)

// Branch checks a branch name against the type/short-description rule.
func Branch(name string) []string {
	if !typeRe.MatchString(name) || lockName(name) {
		return []string{"branch " + quote(name) + " does not match type/short-description. The types are feature, fix, docs, chore, refactor, test, ci, perf, build, revert"}
	}
	return nil
}

// typeAliases maps the usual short and other forms of a type to the type.
var typeAliases = map[string]string{
	"feature": "feature", "feat": "feature", "features": "feature",
	"fix": "fix", "bugfix": "fix", "hotfix": "fix", "bug": "fix",
	"docs": "docs", "doc": "docs",
	"chore": "chore", "chores": "chore",
	"refactor": "refactor", "refact": "refactor",
	"test": "test", "tests": "test",
	"ci": "ci", "perf": "perf", "performance": "perf",
	"build": "build", "revert": "revert",
}

var notWordRe = regexp.MustCompile(`[^a-z0-9]+`)

// SuggestBranch turns a refused branch name into one that Branch accepts. It keeps the words of
// the old name. A name that says no type gets feature.
func SuggestBranch(name string) string {
	lower := strings.ToLower(name)
	kind, rest := "feature", lower
	if i := strings.IndexAny(lower, "/-_"); i > 0 {
		if t := typeAliases[lower[:i]]; t != "" {
			kind, rest = t, lower[i+1:]
		}
	}
	desc := strings.Trim(notWordRe.ReplaceAllString(rest, "-"), "-")
	if desc == "" {
		desc = "work"
	}
	return kind + "/" + desc
}

// Shaped reports whether a name has the type/short-description shape, with any type. A project
// can add a type of its own, and its check decides that.
func Shaped(name string) bool { return shapeRe.MatchString(name) && !lockName(name) }

// lockName reports whether git refuses a name for its .lock ending.
func lockName(name string) bool { return strings.HasSuffix(name, ".lock") }

// Protected reports whether a name reads as main or master. Git reads main, heads/main, and
// refs/heads/main as the same branch. A file system can ignore the case of the letters.
func Protected(name string) bool {
	return protected[strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(name), "refs/"), "heads/")]
}

// Commit checks a commit on a branch, with its message.
func Commit(branch, message string) []string {
	var out []string
	if protected[branch] {
		out = append(out, "never commit to "+branch+". Work on a branch")
	}
	out = append(out, Credit(message)...)
	return out
}

// Credit refuses an AI credit line in a commit message or a pull request body.
func Credit(text string) []string {
	if creditRe.MatchString(text) {
		return []string{"the text has an AI credit line. Add none to a commit message or a pull request body"}
	}
	return nil
}

// Push checks the arguments of a git push.
func Push(args []string) []string {
	var out []string
	// The first word that is no flag names the remote. Each word after it is a refspec.
	remote, value := false, false
	for _, a := range args {
		if value {
			value = false
			continue
		}
		// The letters before o are flags. What follows o is its value.
		short := ""
		if len(a) > 1 && a[0] == '-' && a[1] != '-' {
			short, _, _ = strings.Cut(a[1:], "o")
			value = a == "-o"
		}
		switch {
		case a == "-f" || Is(a, "--force") || Is(a, "--force-with-lease") || (strings.HasPrefix(a, "+") && len(a) > 1):
			out = append(out, "never force-push")
		case Is(a, "--no-verify"):
			out = append(out, "never skip the hooks with --no-verify")
		case strings.Contains(short, "d") || Is(a, "--delete") || Is(a, "--prune") || Is(a, "--mirror"):
			out = append(out, "never delete a ref on the server")
		case Is(a, "--all") || Is(a, "--branches"):
			out = append(out, "never push every branch. Name the branch")
		case Is(a, "--receive-pack") || Is(a, "--exec"):
			out = append(out, "never name a program for the push to run")
		case a == "--push-option" || a == "--repo":
			value = true
		case strings.HasPrefix(a, "-"):
		case !remote:
			remote = true
		default:
			src, dst, renamed := strings.Cut(a, ":")
			switch {
			case renamed && src == "":
				out = append(out, "never delete a ref on the server")
			// Git reads main, heads/main, and refs/heads/main as the same branch.
			case renamed && protected[strings.TrimPrefix(strings.TrimPrefix(dst, "refs/"), "heads/")]:
				out = append(out, "never push another name to "+dst)
			}
		}
	}
	return out
}

func quote(s string) string { return `"` + s + `"` }
