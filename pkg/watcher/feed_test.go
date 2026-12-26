//go:build !windows

package watcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeForge answers each read with the state of one pull request, and counts the reads.
type fakeForge struct {
	mu    sync.Mutex
	state map[string]string // the token to the state that it reads
	reads map[string]int
}

func (f *fakeForge) read(_ context.Context, w Watch) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads[w.Token]++
	switch s := f.state[w.Token]; s {
	case "":
		return nil, fmt.Errorf("the forge refused the token %s", w.Token)
	case "bad":
		return json.RawMessage("not json"), nil
	default:
		return json.RawMessage(`{"ci":"` + s + `"}`), nil
	}
}

func (f *fakeForge) set(token, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state[token] = state
}

func (f *fakeForge) count(token string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads[token]
}

// watching starts a watcher with a fake forge and a short tick.
func watching(t *testing.T, state map[string]string) (*fakeForge, string, *Server) {
	t.Helper()
	dir := shortDir(t)
	s, err := Listen(dir, "v1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeForge{state: state, reads: map[string]int{}}
	s.Reader, s.minInterval = f.read, 5*time.Millisecond
	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background()) }()
	t.Cleanup(func() {
		s.Stop()
		ended(t, done)
	})
	return f, dir, s
}

// follow returns the messages of one watch.
func follow(ctx context.Context, t *testing.T, dir, token string) chan Message {
	t.Helper()
	got := make(chan Message, 100)
	w := Watch{Kind: "forgejo", Base: "https://forge.example", Repo: "o/r", PR: 7, Token: token}
	go func() {
		_ = Follow(ctx, dir, "v1", w, func(m Message) bool {
			got <- m
			return true
		})
		close(got)
	}()
	return got
}

func next(t *testing.T, c chan Message) Message {
	t.Helper()
	select {
	case m := <-c:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("no message")
		return Message{}
	}
}

func TestClientsShareTheReadsOfOneToken(t *testing.T) {
	f, dir, s := watching(t, map[string]string{"one": "pending", "two": "green"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b := follow(ctx, t, dir, "one"), follow(ctx, t, dir, "one")
	other := follow(ctx, t, dir, "two")
	for _, c := range []chan Message{a, b} {
		if m := next(t, c); m.Type != "snapshot" || m.PR != 7 || string(m.Snapshot) != `{"ci":"pending"}` {
			t.Fatalf("%+v", m)
		}
	}
	// A second token has its own reads and its own answer.
	if m := next(t, other); string(m.Snapshot) != `{"ci":"green"}` {
		t.Fatalf("%+v", m)
	}
	s.mu.Lock()
	feeds := len(s.feeds)
	s.mu.Unlock()
	if feeds != 2 {
		t.Fatalf("%d feeds", feeds)
	}
	// Only a change goes out.
	f.set("one", "red")
	for _, c := range []chan Message{a, b} {
		if m := next(t, c); string(m.Snapshot) != `{"ci":"red"}` {
			t.Fatalf("%+v", m)
		}
	}
	if f.count("one") < 2 {
		t.Fatalf("%d reads", f.count("one"))
	}
	// With no client, the reads end.
	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.mu.Lock()
		feeds = len(s.feeds)
		s.mu.Unlock()
		if feeds == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d feeds stay", feeds)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A client that joins a feed must not get the state from before it asked.
func TestANewClientGetsAReadOfNow(t *testing.T) {
	f, dir, s := watching(t, map[string]string{"one": "old"})
	s.minInterval = time.Hour
	first := follow(t.Context(), t, dir, "one")
	next(t, first)
	f.set("one", "new")
	second := follow(t.Context(), t, dir, "one")
	for _, c := range []chan Message{second, first} {
		if m := next(t, c); string(m.Snapshot) != `{"ci":"new"}` {
			t.Fatalf("%+v", m)
		}
	}
	// A third client gets an answer too, though nothing changed.
	if m := next(t, follow(t.Context(), t, dir, "one")); string(m.Snapshot) != `{"ci":"new"}` {
		t.Fatalf("%+v", m)
	}
}

func TestAReadErrorHidesTheToken(t *testing.T) {
	f, dir, _ := watching(t, map[string]string{})
	got := follow(t.Context(), t, dir, "sesame")
	if m := next(t, got); m.Type != "error" || strings.Contains(m.Error, "sesame") || !strings.Contains(m.Error, "***") {
		t.Fatalf("%+v", m)
	}
	f.set("sesame", "bad")
	if m := next(t, got); !strings.Contains(m.Error, "no JSON") {
		t.Fatalf("%+v", m)
	}
}

func TestAStoppedClientHoldsUpNoOther(t *testing.T) {
	f, dir, _ := watching(t, map[string]string{"one": "pending"})
	// This client asks and then never reads.
	conn, err := net.Dial("unix", socketPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ask := `{"type":"hello","protocol":1}` + "\n" +
		`{"type":"watch","watch":{"kind":"forgejo","base":"https://forge.example","repo":"o/r","pr":7,"token":"one"}}` + "\n"
	if _, err := conn.Write([]byte(ask)); err != nil {
		t.Fatal(err)
	}
	got := follow(t.Context(), t, dir, "one")
	next(t, got)
	for i := range 5 {
		state := fmt.Sprintf("s%d", i)
		f.set("one", state)
		if m := next(t, got); string(m.Snapshot) != `{"ci":"`+state+`"}` {
			t.Fatalf("%+v", m)
		}
	}
}

func TestFollowRefusals(t *testing.T) {
	ctx := context.Background()
	if err := Follow(ctx, shortDir(t), "v1", Watch{}, nil); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("no watcher: %v", err)
	}
	dir := shortDir(t)
	serve(t, dir, time.Minute)
	var got []string
	for _, w := range []Watch{{}, {Kind: "forgejo", Base: "b", Repo: "o/r", PR: 1}} {
		if err := Follow(ctx, dir, "v1", w, func(m Message) bool {
			got = append(got, m.Error)
			return false
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || !strings.Contains(got[0], "names kind") || !strings.Contains(got[1], "cannot read a forge yet") {
		t.Fatalf("%q", got)
	}
}
