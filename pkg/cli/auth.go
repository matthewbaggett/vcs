package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/session"
	"git.grey.ooo/packages/vcs/pkg/vault"
)

// AuthEnv is what the auth verbs take from outside the process.
type AuthEnv struct {
	System *auth.System
	// Kind finds the forge of a host.
	Kind func(host string) (forge.Kind, error)
	// APIBase is the API root of a host. A nil value takes the default of package auth.
	APIBase func(kind forge.Kind, host string) string
	// Open shows an address in the browser. A nil value, or an error, leaves the printed address.
	Open func(url string) error
	HTTP *http.Client
}

// authForge is one forge of the repository.
type authForge struct {
	host, repo string
	kind       forge.Kind
	// home is true for the home remote, and for the host that --host names.
	home bool
}

const adviceSetup = "run vcs auth setup"

func init() {
	NounPurpose["auth"] = "Find or collect the token of each forge."
	Examples["auth setup"] = "$ vcs auth setup\nUse the token from tea config for git.example.com? [Y/n] y\ngit.example.com\ttea\tready as maria\n\nDone. vcs has a token for git.example.com.\n  Used for:    every repository of git.example.com\n  Account:     maria\n  Kept in:     the system keyring\n  To undo:     vcs auth logout --host git.example.com"
	Examples["auth status"] = "$ vcs auth status\ngit.example.com\tforgejo\ttea\tready as maria\nwrite access is not tested. The verbs need write:repository, write:issue, and write:package\ngit.example.com: the token is in the vault /home/maria/.config/vcs/secrets.vault (encrypted; its key is in the system keyring)\nvcs holds these secrets in the vault /home/maria/.config/vcs/secrets.vault (encrypted; its key is in the system keyring):\n  token of git.example.com"
	Examples["auth logout"] = "$ vcs auth logout --host git.example.com\nok"
	hints := func(ok, fail, usage string) map[string]string {
		return map[string]string{OutOK: ok, OutFail: fail, OutUsage: usage, OutUnavailable: "stop and ask the user. This host has no driver yet"}
	}
	Tree = append(Tree,
		Verb{
			Noun: "auth", Name: "setup",
			Usage:   "vcs auth setup [--yes] [--new] [--host-wide] [--host <host>] [--repo <owner/name>]",
			Summary: "Find a token for each forge of the repository, test it with read calls, and keep it. vcs keeps each token and web session in one encrypted file, secrets.vault, in its config directory. No password opens it. The system keyring holds its key. A Linux session with no Secret Service has no keyring. Then the key goes to a file under ~/.local/share/vcs/keys. Any program of your user can then read the secrets. Setup asks before it stores a token that way, and --yes accepts. When a keyring answers later, run setup again to move the key there. It looks in the environment, the vcs store, tea, fj, gh, and the git credential helpers. When vcs holds no token for github.com, each command uses the token of gh. With no token that works, it goes through three steps: open the page for the smallest token, set what the token can do, and paste it at a hidden prompt. It keeps that token for this repository only. When a token reaches more than the repository, it says how to narrow it. It never prints a token.",
			Output:  "One row for each forge: the host, the source, and the result. The other lines go to standard error.",
			Flags: []Flag{
				{"--yes", "Take the first token that works, and ask nothing about it. With no keyring, keep the key of the vault in a file."},
				{"--new", "Skip the found tokens, and paste a new one."},
				{"--host-wide", "Keep a pasted token for every repository of the host, not for this repository only."},
			},
			Exits: []string{"0 each forge has a token that works", "1 a forge has no token that works, or a call failed", "64 usage error", "69 no forge here has a driver"},
			Hints: hints("", "stop and ask the user to run vcs auth setup in a terminal. Never ask for a token in chat", "run vcs auth setup, or add --yes to take a found token"),
		},
		Verb{
			Noun: "auth", Name: "status",
			Usage:   "vcs auth status [--host <host>] [--repo <owner/name>]",
			Summary: "Show which source gives the token of this repository on each forge, and test it with read calls. It says whether the vault or the keyring holds a stored token, where the key of the vault is, and which tokens and web sessions vcs holds. It moves nothing: an old token file moves into the vault at the next sign-in or sign-out. An old session file moves only at session login, import, or logout of its host. It never prints a token.",
			Output:  "One row for each forge: the host, the kind, the source, and the result. The places of stored tokens and the names of the stored secrets go to standard error.",
			Exits:   []string{"0 each forge has a token that works", "1 a forge has no token that works, or a call failed", "64 usage error", "69 no forge here has a driver"},
			Hints:   hints("", "stop and ask the user to run vcs auth setup", "run vcs auth status"),
		},
		Verb{
			Noun: "auth", Name: "logout",
			Usage:   "vcs auth logout [--host <host>]",
			Summary: "Delete the tokens that vcs stored for one host and for this repository. They leave the vault and the keyring. A token in another program stays there, and vcs still uses the tea login, or on GitHub the token of gh. A web session stays too, until vcs session logout ends it.",
			Output:  "`ok`.",
			Exits:   []string{"0 forgotten", "1 there is no host, or a file cannot change", "64 usage error"},
			Hints:   hints("", "pass --host with the host to forget", "run vcs auth logout --host <host>"),
		},
	)
}

// authForges lists each forge of the repository, one for each host. --host names one host.
func authForges(ctx context.Context, o opts, env Env) []authForge {
	var buf bytes.Buffer
	if env.Exec != nil && env.Exec(ctx, "git", []string{"remote", "-v"}, &buf, io.Discard) != 0 {
		buf.Reset()
	}
	var urls []string
	// origin comes first, because it is the home remote.
	if env.RemoteURL != nil {
		if u, err := env.RemoteURL(); err == nil {
			urls = append(urls, u)
		}
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			urls = append(urls, f[1])
		}
	}
	var out []authForge
	seen := map[string]bool{}
	for _, u := range urls {
		host, repo, err := forge.ParseRemote(u)
		if err != nil || seen[host] || (o.host != "" && host != o.host) {
			continue
		}
		seen[host] = true
		out = append(out, authForge{host: host, repo: repo})
	}
	if len(out) == 0 && o.host != "" {
		out = []authForge{{host: o.host}}
	}
	if o.repo != "" && len(out) == 1 {
		out[0].repo = o.repo
	}
	if len(out) > 0 {
		out[0].home = true
	}
	return out
}

// system is the machine as one forge may see it. VCS_TOKEN and FORGEJO_TOKEN_FILE name no host,
// so only the home forge gets them. Another Forgejo remote can belong to a stranger.
func (f authForge) system(env Env) *auth.System {
	sys := env.Auth.System
	if f.home || f.kind == forge.KindGitHub {
		return sys
	}
	c := *sys
	c.Getenv = func(k string) string {
		if k == "VCS_TOKEN" || k == "FORGEJO_TOKEN_FILE" {
			return ""
		}
		return sys.Getenv(k)
	}
	return &c
}

func authVerb(ctx context.Context, v Verb, o opts, env Env) int {
	setupOnly := o.flags["yes"] + o.flags["new"] + o.flags["host-wide"]
	if len(o.pos) != 0 || (setupOnly != "" && v.Name != "setup") {
		return usage(env, v)
	}
	if env.Auth == nil {
		fprintln(env.Stderr, "vcs: this build has no auth support")
		return ExitUnavailable
	}
	if v.Name == "status" {
		defer listSecrets(env)
	}
	forges := authForges(ctx, o, env)
	if len(forges) == 0 {
		fprintln(env.Stderr, "vcs: no forge remote here. Pass --host.")
		return ExitFail
	}
	sys := env.Auth.System
	if v.Name == "logout" {
		// Only the first host: the one of --host, or of the home remote.
		host, repo := forges[0].host, forges[0].repo
		if err := sys.Remember(host, ""); err != nil {
			return fail(env, err)
		}
		if err := sys.Delete(ctx, host); err != nil {
			return fail(env, err)
		}
		if repo != "" {
			owner := auth.OwnerKey(host, repo)
			if err := sys.Remember(owner, ""); err != nil {
				return fail(env, err)
			}
			if err := sys.Delete(ctx, owner); err != nil {
				return fail(env, err)
			}
			if err := sys.PointRepo(ctx, host, ""); err != nil {
				fprintf(env.Stderr, "vcs: %v\n", err)
			}
			if err := sys.Delete(ctx, auth.RepoKey(host, repo)); err != nil {
				return fail(env, err)
			}
		}
		// This verb removes tokens only. A session file of an earlier vcs is readable text.
		if old := env.vault().OldFile(vault.SessionEntry(host)); old != "" {
			fprintf(env.Stderr, "vcs: %s still holds a web session as readable text. Run vcs session logout --host %s\n", old, host)
		}
		fprintln(env.Stdout, "ok")
		return ExitOK
	}

	code, known := ExitOK, 0
	for _, f := range forges {
		kind, err := env.Auth.Kind(f.host)
		if err != nil || (kind != forge.KindForgejo && kind != forge.KindGitea && kind != forge.KindGitHub) {
			fprintf(env.Stderr, "vcs: %s: no driver for this host, so vcs skips it\n", f.host)
			continue
		}
		known++
		f.kind = kind
		var good bool
		if v.Name == "status" {
			good = authStatus(ctx, f, env)
		} else {
			good = authSetup(ctx, f, o, env)
		}
		if !good {
			code = ExitFail
		}
	}
	if known == 0 {
		return ExitUnavailable
	}
	return code
}

func authProbe(ctx context.Context, f authForge, tok auth.Secret, env Env) (auth.Report, error) {
	base := auth.APIBase
	if env.Auth.APIBase != nil {
		base = env.Auth.APIBase
	}
	return auth.Probe(ctx, env.Auth.HTTP, f.kind, base(f.kind, f.host), f.repo, tok)
}

// describe puts one report in words.
func describe(r auth.Report) string {
	if r.Rejected {
		return "the server refused it"
	}
	s := "ready"
	if r.NoRepo {
		s = "it cannot read the repository"
	}
	if r.User != "" {
		s += " as " + r.User
	}
	if len(r.Missing) > 0 {
		s += ", missing: " + strings.Join(r.Missing, ", ")
	}
	if r.Wider != "" {
		s += "; " + r.Wider
	}
	return s
}

func authStatus(ctx context.Context, f authForge, env Env) bool {
	if why := f.system(env).Withheld(ctx, f.kind, f.host, f.repo); why != "" {
		fprintf(env.Stderr, "vcs: %s\n", why)
	}
	found, ok := f.system(env).Current(ctx, f.kind, f.host, f.repo)
	if !ok {
		row(env, f.host, string(f.kind), "none", "no token")
		fprintf(env.Stderr, "vcs: %s: %s\n", f.host, adviceSetup)
		return false
	}
	r, err := authProbe(ctx, f, found.Token, env)
	if err != nil {
		row(env, f.host, string(f.kind), found.Source, "not tested")
		fprintf(env.Stderr, "vcs: %s: %v\n", f.host, err)
		return false
	}
	repoOnly := found.Source == auth.SourceRepo || found.Source == auth.SourceOwner
	if repoOnly {
		r = r.ForRepo(f.kind)
	}
	row(env, f.host, string(f.kind), found.Source, describe(r))
	sayPlace(ctx, env, f, found.Source)
	if u := auth.Untested(f.kind, repoOnly); u != "" && r.Good() {
		fprintln(env.Stderr, u)
	}
	if !r.Good() {
		fprintf(env.Stderr, "vcs: %s: %s\n", f.host, adviceSetup)
	}
	return r.Good()
}

// authSetup gets one forge to a token that works. It reports whether it did.
func authSetup(ctx context.Context, f authForge, o opts, env Env) bool {
	yes := o.flags["yes"] == "true"
	found := f.system(env).Find(ctx, f.kind, f.host, f.repo)
	fprintf(env.Stderr, "%s (%s)\n", f.host, f.kind)
	if why := f.system(env).Withheld(ctx, f.kind, f.host, f.repo); why != "" {
		fprintf(env.Stderr, "vcs: %s\n", why)
	}

	type candidate struct {
		auth.Found
		auth.Report
	}
	var full, partial []candidate
	probe := found
	if o.flags["new"] == "true" {
		probe = nil
	}
	for _, fd := range probe {
		r, err := authProbe(ctx, f, fd.Token, env)
		if err != nil {
			fprintf(env.Stderr, "vcs: %s: %v\n", f.host, err)
			return false
		}
		if fd.Source == auth.SourceRepo || fd.Source == auth.SourceOwner {
			r = r.ForRepo(f.kind)
		}
		fprintf(env.Stderr, "  found in %s: %s\n", fd.Detail, describe(r))
		switch {
		case !r.Good():
		case len(r.Missing) == 0:
			full = append(full, candidate{fd, r})
		default:
			partial = append(partial, candidate{fd, r})
		}
	}
	// A token with every scope comes before one that lacks some.
	take := append(full, partial...)
	for _, c := range take {
		if !yes {
			if !env.IsTerminal {
				break
			}
			if !confirm(env, "Use the token from "+c.Detail+" for "+f.host+"?", true) {
				continue
			}
		}
		return authTake(ctx, f, c.Found, c.Report, found, env, yes)
	}
	if !env.IsTerminal || env.ReadPassword == nil {
		if len(full)+len(partial) > 0 {
			fprintf(env.Stderr, "vcs: %s: pass --yes to take a found token\n", f.host)
		} else {
			fprintf(env.Stderr, "vcs: %s: no token taken. Run vcs auth setup in a terminal. The token page is %s\n", f.host, auth.TokenPage(f.kind, f.host, f.repo))
		}
		row(env, f.host, "none", "no token")
		return false
	}
	return authPaste(ctx, f, o, found, env)
}

// authTake copies a found token into the store, unless it is there, and offers the web session.
func authTake(ctx context.Context, f authForge, fd auth.Found, r auth.Report, found []auth.Found, env Env, yes bool) bool {
	sys := env.Auth.System
	kept, usedFor := "", "every repository of "+f.host
	switch fd.Source {
	case auth.SourceRepo:
		usedFor = f.repo + " only"
	case auth.SourceOwner:
		usedFor = "every repository of " + auth.Owner(f.repo)
	}
	if fd.Source != auth.SourceRepo && fd.Source != auth.SourceOwner {
		if fd.Source != auth.SourceStore {
			where, err := keepToken(ctx, env, f.host, fd.Token, yes)
			if err != nil {
				fprintf(env.Stderr, "vcs: %v\n", err)
				row(env, f.host, "none", "no token")
				return false
			}
			kept = where
		}
		if err := sys.Remember(f.host, fd.Source); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return false
		}
	}
	if kept == "" {
		kept = keptToken(ctx, env, storeKey(f, fd.Source), fd.Token)
	}
	warnEnv(fd.Source, found, env)
	offerSession(ctx, f, env)
	row(env, f.host, fd.Source, describe(r))
	setupSummary{usedFor, kept, auth.Untested(f.kind, fd.Source == auth.SourceRepo), r}.print(env, f)
	if r.Wider != "" && f.repo != "" {
		fprintf(env.Stderr, "For a token of %s only, run vcs auth setup --new\n", f.repo)
	}
	return true
}

// warnEnv says that a token variable wins over the token that setup took.
func warnEnv(source string, found []auth.Found, env Env) {
	if source != auth.SourceEnv && len(found) > 0 && found[0].Source == auth.SourceEnv {
		fprintf(env.Stderr, "vcs: %s is set, and it wins over this choice. Unset it to use the choice\n", found[0].Detail)
	}
}

// authPaste opens the token page, reads a token from a hidden prompt, tests it, and stores it.
// Without --host-wide, it asks for the smallest token and keeps it for this repository.
func authPaste(ctx context.Context, f authForge, o opts, found []auth.Found, env Env) bool {
	sys := env.Auth.System
	perRepo := f.repo != "" && o.flags["host-wide"] != "true"
	repo, key := "", f.host
	if perRepo {
		repo, key = f.repo, auth.RepoKey(f.host, f.repo)
	}
	fprintf(env.Stderr, "\nLet's make a token for %s. There are three steps.\n", key)
	stepOpen(env, auth.TokenPage(f.kind, f.host, repo))
	stepChoose(env, f.kind, repo)
	stepPaste(env)
paste:
	for try := 0; try < 3; try++ {
		fprintf(env.Stderr, "Paste the token for %s. It stays hidden. (Enter skips): ", key)
		p, err := env.ReadPassword()
		fprintln(env.Stderr)
		tok := auth.Secret(strings.TrimSpace(p))
		if err != nil || tok == "" {
			break
		}
		r, err := authProbe(ctx, f, tok, env)
		if err != nil {
			fprintf(env.Stderr, "vcs: %s: %v\n", f.host, err)
			break
		}
		if perRepo {
			r = r.ForRepo(f.kind)
		}
		if !r.Good() {
			fprintf(env.Stderr, "That token did not work: %s. Copy it again, and paste it here.\n", describe(r))
			continue
		}
		for perRepo && r.Wider != "" {
			choice := askWider(env, f, r)
			if choice == wideKeep {
				break
			}
			if choice == wideOwner {
				return authOwner(ctx, f, tok, r, found, env, o.flags["yes"] == "true")
			}
			if f.kind != forge.KindGitHub {
				fprintf(env.Stderr, "Delete that token on %s, and make one that is limited to %s.\n", f.host, f.repo)
				try = -1
				continue paste
			}
			if !stepNarrow(env, f.repo) {
				break
			}
			if r, err = authProbe(ctx, f, tok, env); err != nil || !r.Good() {
				fprintf(env.Stderr, "vcs: %s: the new test did not pass. Run vcs auth setup --new\n", f.host)
				break paste
			}
		}
		where, err := keepToken(ctx, env, key, tok, o.flags["yes"] == "true")
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			break
		}
		if perRepo {
			if err := sys.PointRepo(ctx, f.host, f.repo); err != nil {
				_ = sys.Delete(ctx, key)
				fprintf(env.Stderr, "vcs: %v. Run vcs auth setup --host-wide to keep the token for the host\n", err)
				break
			}
		}
		source, usedFor := auth.SourceStore, "every repository of "+f.host
		if perRepo {
			source, usedFor = auth.SourceRepo, f.repo+" only ("+auth.RepoFileName+" records this, and git ignores it)"
		} else if err := sys.Remember(f.host, source); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			break
		}
		warnEnv(source, found, env)
		offerSession(ctx, f, env)
		row(env, f.host, source, describe(r))
		setupSummary{usedFor, where, auth.Untested(f.kind, perRepo), r}.print(env, f)
		return true
	}
	row(env, f.host, "none", "no token")
	return false
}

// authOwner keeps a pasted token for every repository of the owner. A key of this repository
// would win over it, so it goes away.
func authOwner(ctx context.Context, f authForge, tok auth.Secret, r auth.Report, found []auth.Found, env Env, yes bool) bool {
	sys := env.Auth.System
	key := auth.OwnerKey(f.host, f.repo)
	where, err := keepToken(ctx, env, key, tok, yes)
	if err == nil {
		err = sys.Remember(key, auth.SourceOwner)
	}
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return false
	}
	// Outside a checkout there is no pointer to remove.
	_ = sys.PointRepo(ctx, f.host, "")
	if err := sys.Delete(ctx, auth.RepoKey(f.host, f.repo)); err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return false
	}
	warnEnv(auth.SourceOwner, found, env)
	offerSession(ctx, f, env)
	row(env, f.host, auth.SourceOwner, describe(r))
	setupSummary{"every repository of " + auth.Owner(f.repo), where, auth.Untested(f.kind, false), r}.print(env, f)
	return true
}

// offerSession asks to sign in to the web side. Rerun and board writes on Forgejo need it.
func offerSession(ctx context.Context, f authForge, env Env) {
	if f.kind == forge.KindGitHub || !env.IsTerminal || env.ReadPassword == nil {
		return
	}
	if _, _, err := session.Load(env.vault(), f.host); err == nil {
		return
	}
	if !confirm(env, "Sign in to the web side of "+f.host+" too? ci rerun and board writes need it", false) {
		return
	}
	login, ok := Find("session", "login")
	if ok {
		sessionVerb(ctx, login, opts{host: f.host, flags: map[string]string{}}, env)
	}
}

// confirm asks a yes or no question. An empty answer takes def. The end of input is a no.
func confirm(env Env, question string, def bool) bool {
	mark := "[y/N]"
	if def {
		mark = "[Y/n]"
	}
	fprintf(env.Stderr, "%s %s ", question, mark)
	answer, ok := readLine(env)
	if !ok {
		return false
	}
	switch answer {
	case "":
		return def
	case "y", "yes":
		return true
	}
	return false
}

// noToken names vcs auth setup after a call failed with no token for the host.
func noToken(ctx context.Context, env Env, host, repo string, code int) {
	if env.Auth == nil || (code != ExitFail && code != ExitUnavailable) {
		return
	}
	kind, err := env.Auth.Kind(host)
	if err != nil {
		return
	}
	if _, ok := env.Auth.System.Current(ctx, kind, host, repo); !ok {
		fprintf(env.Stderr, "vcs: no token for %s. To fix it, %s\n", host, adviceSetup)
	}
}
