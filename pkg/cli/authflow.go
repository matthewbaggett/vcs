package cli

// The words of the token add flow. The flow shows one step at a time, and each step ends with
// what the person does next.

import (
	"strings"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/forge"
)

// readLine reads one line of the person. It reads one byte at a time, so that a later prompt
// still gets its own line. The second result is false at the end of input with nothing typed.
func readLine(env Env) (string, bool) {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := env.Stdin.Read(b)
		if n == 1 && b[0] == '\n' {
			break
		}
		line = append(line, b[:n]...)
		if err != nil {
			if len(line) == 0 {
				return "", false
			}
			break
		}
	}
	return strings.ToLower(strings.TrimSpace(string(line))), true
}

// stepOpen shows the address of the token page. It opens the browser only after the person says
// so, because a second tab of the page has none of the choices of the first one.
func stepOpen(env Env, page string) {
	fprintln(env.Stderr, "\nStep 1 of 3: open the token page.")
	fprintf(env.Stderr, "  %s\n", page)
	if env.Auth.Open == nil {
		fprintln(env.Stderr, "  Open that address in your browser.")
		return
	}
	fprintf(env.Stderr, "  Press Enter to open it in your browser, or type n if it is open already: ")
	answer, ok := readLine(env)
	if !ok || answer == "n" || answer == "no" {
		fprintln(env.Stderr)
		return
	}
	if err := env.Auth.Open(page); err != nil {
		fprintln(env.Stderr, "  No browser opened. Open that address by hand.")
	}
}

// stepChoose says what to click on the page, and waits until the person has done it.
func stepChoose(env Env, kind forge.Kind, repo string) {
	fprintln(env.Stderr, "\nStep 2 of 3: set what the token can do.")
	scopes := strings.Join(auth.Scopes(kind, repo != ""), ", ")
	switch {
	case repo != "" && kind == forge.KindGitHub:
		fprintf(env.Stderr, "  %s\n", auth.PickRepo(kind, repo))
		fprintln(env.Stderr, "  The permissions are filled in already.")
	case repo != "":
		fprintf(env.Stderr, "  %s\n", auth.PickRepo(kind, repo))
		fprintf(env.Stderr, "  Give it these scopes: %s\n", scopes)
	case kind == forge.KindGitHub:
		fprintln(env.Stderr, "  The scopes are ticked already. Pick an expiry date.")
	default:
		fprintf(env.Stderr, "  Give it these scopes: %s\n", scopes)
	}
	fprintf(env.Stderr, "  Press Enter when that is done: ")
	if _, ok := readLine(env); !ok {
		fprintln(env.Stderr)
	}
}

func stepPaste(env Env) {
	fprintln(env.Stderr, "\nStep 3 of 3: make the token, and give it to vcs.")
	fprintln(env.Stderr, "  Click the button that generates the token, then copy the token.")
}

// The choices for a token that reaches more than the repository.
const (
	wideNarrow = "1"
	wideKeep   = "2"
	wideOwner  = "3"
)

// askWider asks what to do with a token that reaches too much. An empty answer takes the narrow
// choice. The end of input keeps the token for this repository only.
func askWider(env Env, f authForge, r auth.Report) string {
	fprintf(env.Stderr, "\nThe token works, but it can do too much: %s.\n", r.Wider)
	if f.kind == forge.KindGitHub {
		fprintf(env.Stderr, "  1  Limit it to %s now, then test it again (recommended)\n", f.repo)
	} else {
		fprintf(env.Stderr, "  1  Paste a token that is limited to %s (recommended)\n", f.repo)
	}
	fprintln(env.Stderr, "  2  Keep it for this repository as it is")
	if r.OwnerWide {
		fprintf(env.Stderr, "  3  Use it for every repository of %s\n", auth.Owner(f.repo))
	}
	for {
		fprintf(env.Stderr, "Type a number, or press Enter for 1: ")
		answer, ok := readLine(env)
		switch {
		case !ok:
			fprintln(env.Stderr)
			return wideKeep
		case answer == "" || answer == wideNarrow:
			return wideNarrow
		case answer == wideKeep:
			return wideKeep
		case answer == wideOwner && r.OwnerWide:
			return wideOwner
		}
	}
}

// stepNarrow says how to limit a GitHub token that exists. GitHub keeps the same token, so the
// person pastes nothing again. It reports false at the end of input.
func stepNarrow(env Env, repo string) bool {
	fprintln(env.Stderr, "\nLimit the token. It stays the same token, so you paste nothing again.")
	fprintln(env.Stderr, "  Open https://github.com/settings/personal-access-tokens and click the name of the token.")
	fprintln(env.Stderr, "  Click \"Edit\" beside \"Access on\".")
	fprintf(env.Stderr, "  %s\n", auth.PickRepo(forge.KindGitHub, repo))
	fprintln(env.Stderr, "  Click \"Update\".")
	fprintf(env.Stderr, "  Press Enter to test the token again: ")
	_, ok := readLine(env)
	return ok
}

// setupSummary is the last thing that setup says: what vcs now does, and how to undo it.
type setupSummary struct {
	usedFor, keptIn, untested string
	report                    auth.Report
}

func (s setupSummary) print(env Env, f authForge) {
	fprintf(env.Stderr, "\nDone. vcs has a token for %s.\n", f.host)
	line := func(name, value string) {
		if value != "" {
			fprintf(env.Stderr, "  %-12s %s\n", name+":", value)
		}
	}
	line("Used for", s.usedFor)
	line("Account", s.report.User)
	line("Kept in", s.keptIn)
	line("Missing", strings.Join(s.report.Missing, ", "))
	line("Too wide", s.report.Wider)
	if s.untested != "" {
		line("Not tested", "writing. Setup only reads.")
	}
	line("To undo", "vcs auth logout --host "+f.host)
}

// keptIn names the place of a saved token, and says why it is not the keyring.
func keptIn(where string) string {
	if where == auth.InFile {
		return where + " (no system keyring answered)"
	}
	return where
}
