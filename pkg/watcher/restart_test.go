//go:build !windows

package watcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAReplacedBinaryRestartsTheWatcher(t *testing.T) {
	ctx, dir := context.Background(), shortDir(t)
	binary := filepath.Join(t.TempDir(), "vcs")
	if err := os.WriteFile(binary, []byte("old"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := Listen(dir, "v1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeForge{state: map[string]string{"t": "pending"}, reads: map[string]int{}}
	s.Reader, s.minInterval = f.read, 5*time.Millisecond
	s.Binary, s.check = binary, 5*time.Millisecond
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	t.Cleanup(s.Stop)

	first, result := make(chan struct{}), make(chan error, 1)
	go func() {
		seen := false
		result <- Follow(ctx, dir, "v1", Watch{Kind: "forgejo", Base: "https://forge.example", Repo: "o/r", PR: 7, Token: "t"}, func(Message) bool {
			if !seen {
				seen = true
				close(first)
			}
			return true
		})
	}()
	select {
	case <-first:
	case <-time.After(5 * time.Second):
		t.Fatal("no answer from the watcher")
	}
	// An installer removes the old file, then puts the new one in its place.
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(binary, []byte("newer"), 0o700); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if !errors.Is(err, ErrRestart) {
			t.Fatalf("the client got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the client heard of no restart")
	}
	// The next watcher can start at once.
	next, err := Listen(dir, "v2", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ended(t, done)
	stopped := make(chan error, 1)
	go func() { stopped <- next.Serve(ctx) }()
	next.Stop()
	ended(t, stopped)
}
