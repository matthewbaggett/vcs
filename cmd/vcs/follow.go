package main

import (
	"context"
	"errors"
	"os"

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
		s, err := watcher.NewStarter(dir, buildVersion(), self, os.Environ())
		if err != nil {
			return err
		}
		if err := s.Up(ctx); err != nil {
			return err
		}
		return watcher.Follow(ctx, dir, buildVersion(), watcher.Watch{
			Kind: string(kind), Base: "https://" + host, Repo: repo, PR: pr, Token: secret, Interval: interval,
		}, each)
	}
}
