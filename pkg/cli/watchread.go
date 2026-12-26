package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/watcher"
)

// prReader is the read that the watcher does for its clients. It reads the forge with the token
// of the client, and it runs no git. So a snapshot can leave the conflicted files to the client,
// and it says so with LocalMerge.
func prReader(env Env) watcher.Reader {
	// The watcher serves many clients, so it writes no warning of one read.
	env.Stderr = io.Discard
	return func(ctx context.Context, w watcher.Watch) (json.RawMessage, error) {
		if env.TokenClient == nil {
			return nil, errors.New("this build cannot read a forge")
		}
		c, err := env.TokenClient(w.Kind, w.Base, w.Repo, w.Token)
		if err != nil {
			return nil, err
		}
		fr, ok1 := c.(forge.FeedbackReader)
		er, ok2 := c.(forge.EventReader)
		if !ok1 || !ok2 {
			return nil, forge.ErrUnsupported
		}
		src := &eventSource{c: c, fr: fr, er: er, env: env, n: w.PR}
		snap, err := src.read(ctx)
		if err != nil {
			return nil, err
		}
		return json.Marshal(snap)
	}
}
