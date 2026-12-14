package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// feedbackFlagArgs joins each repeated --pr into one --pr=<n>,<n> flag, because the flag parser
// keeps one value for each flag. It runs only for `vcs pr feedback`.
func feedbackFlagArgs(args []string) []string {
	if len(args) < 2 || args[0] != "pr" || args[1] != "feedback" {
		return args
	}
	var out, prs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--pr" && i+1 < len(args):
			prs = append(prs, args[i+1])
			i++
		case strings.HasPrefix(a, "--pr="):
			prs = append(prs, strings.TrimPrefix(a, "--pr="))
		default:
			out = append(out, a)
		}
	}
	if len(prs) > 0 {
		out = append(out, "--pr="+strings.Join(prs, ","))
	}
	return out
}

// feedbackPRs parses the --pr flag. It returns false for a value that is not a pull request number.
func feedbackPRs(o opts) ([]int, bool) {
	s, ok := o.flags["pr"]
	if !ok {
		return nil, true
	}
	var out []int
	for _, f := range strings.Split(s, ",") {
		n, err := strconv.Atoi(f)
		if err != nil || n < 1 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// feedbackSeenPath returns the file that records the feedback that a person has seen. It sits in
// the git common directory, so every worktree of a checkout shares it.
func feedbackSeenPath(ctx context.Context, env Env) (string, bool) {
	if env.Exec == nil {
		return "", false
	}
	g := gitRunner{ctx: ctx, env: env}
	dir, code := g.query("rev-parse", "--path-format=absolute", "--git-common-dir")
	if code != 0 || dir == "" {
		return "", false
	}
	return filepath.Join(dir, "feedback-seen.tsv"), true
}

func seenKey(repo string, pr, kind, id string) string {
	return repo + "\t" + pr + "\t" + kind + "\t" + id
}

// loadSeen reads the keys that the record holds. A missing file is an empty record.
func loadSeen(path string) map[string]bool {
	seen := map[string]bool{}
	f, err := os.Open(path)
	if err != nil {
		return seen
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		seen[sc.Text()] = true
	}
	return seen
}

// feedbackSeen reads rows of `list` on stdin and records each new one.
func feedbackSeen(ctx context.Context, env Env, repo string) int {
	path, ok := feedbackSeenPath(ctx, env)
	if !ok {
		fprintln(env.Stderr, "vcs: not in a git checkout")
		return ExitUsage
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	defer func() { _ = f.Close() }()
	seen := loadSeen(path)
	in := env.Stdin
	if in == nil {
		return ExitOK
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 5)
		if len(parts) < 3 || parts[2] == "" {
			continue
		}
		key := seenKey(repo, parts[0], parts[1], parts[2])
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err := fmt.Fprintln(f, key); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
	}
	return ExitOK
}

// tsvEscape escapes a field as jq does for @tsv, so a row stays on one line.
func tsvEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`, "\r", `\r`).Replace(s)
}

// ownText tells whether a row is the text that the signed-in user, or a patrol, put there.
func ownText(r forge.FeedbackRow, login string) bool {
	if r.User == login {
		return true
	}
	b := tsvEscape(r.Body)
	return strings.HasPrefix(b, "⏳ claim ") || strings.HasPrefix(b, "patrol: parked") || strings.HasPrefix(b, "feedback-fetcher:")
}

// feedbackList prints one tab-separated row for each piece of feedback.
func feedbackList(ctx context.Context, c forge.Client, env Env, o opts, repo string) int {
	fr, ok := c.(forge.FeedbackReader)
	if !ok {
		fprintln(env.Stderr, "vcs: this host has no feedback support yet")
		return ExitUnavailable
	}
	seenPath, ok := feedbackSeenPath(ctx, env)
	if !ok {
		fprintln(env.Stderr, "vcs: not in a git checkout")
		return ExitUsage
	}
	prs, _ := feedbackPRs(o)
	login, err := fr.CurrentUser(ctx)
	if err != nil {
		return fail(env, err)
	}
	if len(prs) == 0 {
		who := o.flags["author"]
		if who == "" {
			who = login
		}
		all := o.flags["all-authors"] == "true"
		if !all && who == "" {
			fprintln(env.Stderr, "vcs: cannot tell who is signed in. Pass --author or --pr")
			return ExitFail
		}
		if prs, err = fr.FeedbackPRs(ctx, who, all); err != nil {
			return fail(env, err)
		}
	}
	self := o.flags["include-self"] == "true"
	var seen map[string]bool
	if o.flags["new"] == "true" {
		seen = loadSeen(seenPath)
	}
	for _, n := range prs {
		rows, err := fr.Feedback(ctx, n)
		if err != nil {
			return fail(env, err)
		}
		for _, r := range rows {
			if !self && ownText(r, login) {
				continue
			}
			if seen != nil && seen[seenKey(repo, strconv.Itoa(r.PR), r.Kind, strconv.FormatInt(r.ID, 10))] {
				continue
			}
			fprintf(env.Stdout, "%d\t%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.PR, r.Kind, r.ID,
				tsvEscape(r.User), tsvEscape(r.Created), tsvEscape(r.State), tsvEscape(r.Location), tsvEscape(r.Body),
				tsvEscape(orDashStr(r.Thread)), tsvEscape(orDashStr(r.Resolved)))
		}
	}
	return ExitOK
}

func orDashStr(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
