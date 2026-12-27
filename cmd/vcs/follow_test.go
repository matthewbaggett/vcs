package main

import (
	"context"
	"errors"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/watcher"
)

func TestFollowingAsksAgainAfterARestart(t *testing.T) {
	other := errors.New("no token")
	for _, c := range []struct {
		answers []error
		want    error
		asks    int
	}{
		{[]error{watcher.ErrRestart, nil}, nil, 2},
		{[]error{other}, other, 1},
		{[]error{watcher.ErrRestart, watcher.ErrRestart, watcher.ErrRestart}, watcher.ErrRestart, 3},
	} {
		asks := 0
		err := following(context.Background(), func() error {
			asks++
			return c.answers[asks-1]
		})
		if !errors.Is(err, c.want) || asks != c.asks {
			t.Errorf("%v: %v after %d asks", c.answers, err, asks)
		}
	}
}
