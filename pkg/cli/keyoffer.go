package cli

import (
	"context"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/keyfind"
	"git.grey.ooo/packages/vcs/pkg/session"
)

// Keys looks for the logins that the machine already holds, as keyfind does.
type Keys interface {
	Cookies(ctx context.Context, host string, names []string) ([]keyfind.Cookie, error)
	Password(ctx context.Context, host, user string) (string, error)
}

// agree asks a yes or no question, and no is the answer to an empty line. It reads one byte at a
// time, so that it takes no input that a later question needs.
func agree(env Env, format string, a ...any) bool {
	fprintf(env.Stderr, format+" [y/N] ", a...)
	var line []byte
	one := make([]byte, 1)
	for {
		n, err := env.Stdin.Read(one)
		if n == 1 && one[0] != '\n' {
			line = append(line, one[0])
		}
		if err != nil || (n == 1 && one[0] == '\n') {
			break
		}
	}
	answer := strings.ToLower(strings.TrimSpace(string(line)))
	return answer == "y" || answer == "yes"
}

// offerKeys offers each login that the machine holds for the host, and asks before it reads one.
// It reports whether one of them gave a session, which it then keeps.
func offerKeys(ctx context.Context, env Env, base, host, user string) bool {
	if env.Keys == nil {
		return false
	}
	found, err := env.Keys.Cookies(ctx, host, session.RememberNames)
	if err != nil {
		fprintf(env.Stderr, "vcs: cannot search each browser: %v\n", err)
	}
	for _, c := range found {
		note := ""
		if c.Name == "gitea_incredible" {
			note = " Gitea then ends it in the browser, which signs in again."
		}
		if !agree(env, "%s holds a cookie that remembers a login to %s. May vcs use it?%s", c.Browser, host, note) {
			continue
		}
		value, err := c.Value(ctx)
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			continue
		}
		s, next, err := session.SignInAgain(ctx, base, session.Cookie{Name: c.Name, Value: value})
		if err == nil && keep(env, host, s.Name, s.Value, next) {
			saidSession(env, host, "")
			return true
		}
		fprintf(env.Stderr, "vcs: that cookie gave no session: %v\n", err)
	}
	if user == "" && env.KnownUser != nil {
		if user = env.KnownUser(host); user != "" {
			// The API token of that login is for the API. The web pages take no token.
			fprintf(env.Stderr, "A token of tea or fj cannot open a web session, so vcs does not offer it.\n")
		}
	}
	if user == "" {
		user = tokenUser(ctx, env, host)
	}
	if user == "" || !agree(env, "May vcs look in your keyring for the password of %s on %s, and sign in with it?", user, host) {
		return false
	}
	pass, err := env.Keys.Password(ctx, host, user)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return false
	}
	name, value, remember, err := session.Login(ctx, base, user, pass)
	if err != nil || !keep(env, host, name, value, remember) {
		fprintf(env.Stderr, "vcs: that password gave no session: %v\n", err)
		return false
	}
	saidSession(env, host, user)
	return true
}

// keep saves a session, and reports a fault.
func keep(env Env, host, name, value string, remember session.Cookie) bool {
	if err := session.Save(env.vault(), host, name, value, remember); err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return false
	}
	return true
}
