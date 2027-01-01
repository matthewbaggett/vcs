package cli

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"git.grey.ooo/packages/vcs/pkg/watcher"
)

// watcherVerb runs vcs watcher run, status, and stop. They work on this machine only.
func watcherVerb(ctx context.Context, v Verb, o opts, env Env) int {
	if len(o.pos) != 0 {
		return usage(env, v)
	}
	dir, err := watcher.Dir(env.Getenv)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	}
	if v.Name == "run" {
		s, err := watcher.Listen(dir, env.Version, watcher.IdleStop)
		if err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		s.Reader, s.Binary = prReader(env), env.Self
		watcher.MarkServing()
		if env.Carry != nil {
			s.Carry = s.Observe(env.Carry)
			// Each driver of the reader takes the default transport.
			plain := http.DefaultTransport
			http.DefaultTransport = s.Observe(plain)
			defer func() { http.DefaultTransport = plain }()
		}
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := s.Serve(ctx); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		}
		return ExitOK
	}
	m, err := watcher.Ask(ctx, dir, env.Version, v.Name)
	switch {
	// A watcher that does not run needs no stop.
	case v.Name == "stop" && errors.Is(err, watcher.ErrNotRunning):
	case err != nil:
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitFail
	case v.Name == "status":
		fprintf(env.Stdout, "version\t%s\nprotocol\t%d\npid\t%d\nsince\t%s\nclients\t%d\n",
			m.Version, m.Protocol, m.PID, m.Since, m.Clients)
		for _, q := range m.Queue {
			fprintf(env.Stdout, "read\t%s\t%s\t%s#%d\t%d\n", q.Due, q.Base, q.Repo, q.PR, q.Clients)
		}
		return ExitOK
	}
	fprintln(env.Stdout, "ok")
	return ExitOK
}
