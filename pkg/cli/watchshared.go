package cli

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/watcher"
)

// firstAnswer is how long a client waits for the first answer of the watcher.
var firstAnswer = 15 * time.Second

// shared holds what the watcher last sent about one pull request. A nil value stands for no
// watcher, so the client reads the forge itself.
type shared struct {
	mu    sync.Mutex
	snap  *prSnapshot
	heard chan struct{} // closed at the first answer, or at the end of the watch
	once  sync.Once
	late  bool // the first answer did not come in time
}

// followShared asks the watcher for one pull request. Call the second result to leave it.
func followShared(ctx context.Context, env Env, c forge.Client, o opts, n, interval int) (*shared, func()) {
	_, feedback := c.(forge.FeedbackReader)
	_, event := c.(forge.EventReader)
	if env.FollowPR == nil || env.Getenv("VCS_WATCHER") == "off" || o.atRepo == "" || !feedback || !event {
		return nil, func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	s := &shared{heard: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// A fault here needs no message, since the client then reads the forge itself.
		_ = env.FollowPR(ctx, o.atHost, o.atRepo, n, interval, func(m watcher.Message) bool {
			s.take(m)
			return true
		})
		s.take(watcher.Message{})
	}()
	return s, func() {
		cancel()
		<-done
	}
}

// take keeps a snapshot. Any other message drops the one before, so no old state stays.
func (s *shared) take(m watcher.Message) {
	var snap *prSnapshot
	if m.Type == "snapshot" {
		var got prSnapshot
		if json.Unmarshal(m.Snapshot, &got) == nil {
			snap = &got
		}
	}
	s.mu.Lock()
	s.snap = snap
	s.mu.Unlock()
	s.once.Do(func() { close(s.heard) })
}

// latest returns the snapshot of the watcher. It is false when there is none.
func (s *shared) latest(ctx context.Context) (prSnapshot, bool) {
	if s == nil {
		return prSnapshot{}, false
	}
	if !s.late {
		select {
		case <-s.heard:
		case <-ctx.Done():
		case <-time.After(firstAnswer):
			s.late = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.snap == nil {
		return prSnapshot{}, false
	}
	return *s.snap, true
}
