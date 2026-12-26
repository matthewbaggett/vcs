//go:build !windows

package watcher

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shortDir is a private folder with a short name. A socket path has a small size limit.
func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "w")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	return filepath.Join(d, "vcs")
}

// serve starts a watcher and returns the channel that gets the result of Serve.
func serve(t *testing.T, dir string, idle time.Duration) (*Server, chan error) {
	t.Helper()
	s, err := Listen(dir, "v1.2.3", idle)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background()) }()
	t.Cleanup(s.Stop)
	return s, done
}

func ended(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the watcher did not stop")
	}
}

func TestStatusThenStop(t *testing.T) {
	ctx, dir := context.Background(), shortDir(t)
	if _, err := Ask(ctx, dir, "v1", "status"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("before the start: %v", err)
	}
	_, done := serve(t, dir, time.Minute)

	st, err := Ask(ctx, dir, "v1", "status")
	if err != nil || st.Version != "v1.2.3" || st.PID != os.Getpid() || st.Clients != 0 || st.Since == "" {
		t.Fatalf("status: %+v %v", st, err)
	}
	info, err := os.Stat(socketPath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("socket: %v %v", info, err)
	}
	if _, err := Listen(dir, "v2", time.Minute); !errors.Is(err, ErrRunning) {
		t.Fatalf("second watcher: %v", err)
	}
	if _, err := Ask(ctx, dir, "v1", "dance"); err == nil {
		t.Fatal("an unknown message passed")
	}
	if _, err := Ask(ctx, dir, "v1", "stop"); err != nil {
		t.Fatal(err)
	}
	ended(t, done)
	if _, err := Ask(ctx, dir, "v1", "status"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("after the stop: %v", err)
	}
	// The lock is free again.
	s, done := serve(t, dir, time.Minute)
	s.Stop()
	ended(t, done)
}

func TestStopsWhenIdle(t *testing.T) {
	_, done := serve(t, shortDir(t), 20*time.Millisecond)
	ended(t, done)
}

func TestStopsWithItsContext(t *testing.T) {
	s, err := Listen(shortDir(t), "v1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	ended(t, done)
}

func TestRefusesBadMessages(t *testing.T) {
	dir := shortDir(t)
	serve(t, dir, time.Minute)
	for send, want := range map[string]string{
		"not json":                       "one JSON object",
		`{"type":"status"}`:              "send hello first",
		`{"type":"hello","protocol":99}`: "speaks protocol 1, not 99",
	} {
		conn, err := net.Dial("unix", socketPath(dir))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write([]byte(send + "\n")); err != nil {
			t.Fatal(err)
		}
		line, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil || !strings.Contains(line, want) {
			t.Errorf("%s: %q %v", send, line, err)
		}
		_ = conn.Close()
	}
}

func TestRefusesAFolderThatOthersCanOpen(t *testing.T) {
	dir := shortDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(dir, "v1", time.Minute); err == nil || !strings.Contains(err.Error(), "open to other users") {
		t.Fatalf("listen: %v", err)
	}
	if _, err := Ask(context.Background(), dir, "v1", "status"); err == nil || errors.Is(err, ErrNotRunning) {
		t.Fatalf("ask: %v", err)
	}
}

func TestDir(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{"XDG_RUNTIME_DIR": "/run/user/7", "XDG_CACHE_HOME": "/c"}, "/run/user/7/vcs"},
		{map[string]string{"XDG_RUNTIME_DIR": "relative", "XDG_CACHE_HOME": "/c"}, "/c/vcs"},
	} {
		if got, err := Dir(env(c.vars)); err != nil || got != c.want {
			t.Errorf("%v: %q %v", c.vars, got, err)
		}
	}
	if got, err := Dir(env(nil)); err != nil || filepath.Base(got) != "vcs" {
		t.Errorf("no variables: %q %v", got, err)
	}
}
