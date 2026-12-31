package main

import (
	"context"
	"errors"
	"os"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/watcher"
)

// followPR asks the watcher for one pull request of host, and starts a watcher when none runs.
// It sends the token that this command found. Without a token the client reads the forge itself.
func followPR(self string) func(context.Context, string, string, int, int, func(watcher.Message) bool) error {
	return func(ctx context.Context, host, repo string, pr, interval int, each func(watcher.Message) bool) error {
		kind, err := detectKind(host)
		if err != nil {
			return err
		}
		secret := token(kind, host, repo)
		if secret == "" {
			return errors.New("the watcher needs a token")
		}
		dir, err := watcher.Dir(os.Getenv)
		if err != nil {
			return err
		}
		// Linux adds this note to the path of a binary that another file replaced. The new file
		// is at the path without it.
		s, err := watcher.NewStarter(dir, buildVersion(), strings.TrimSuffix(self, " (deleted)"), os.Environ())
		if err != nil {
			return err
		}
		w := watcher.Watch{Kind: string(kind), Base: "https://" + host, Repo: repo, PR: pr, Token: secret, Interval: interval}
		return following(ctx, func() error {
			if err := s.Up(ctx); err != nil {
				return err
			}
			return watcher.Follow(ctx, dir, buildVersion(), w, each)
		})
	}
}

// following runs follow, and runs it again when the watcher restarts for a new binary. It stops
// after a few restarts, so that a file that keeps changing does not hold the command here.
func following(ctx context.Context, follow func() error) error {
	var err error
	for range 3 {
		if err = follow(); !errors.Is(err, watcher.ErrRestart) || ctx.Err() != nil {
			break
		}
	}
	return err
}
