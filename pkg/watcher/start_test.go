//go:build !windows

package watcher

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// helperDir marks the run of the test binary that plays the watcher.
const helperDir = "-watcher-helper="

// TestMain lets the test binary play a detached watcher.
func TestMain(m *testing.M) {
	if last := os.Args[len(os.Args)-1]; strings.HasPrefix(last, helperDir) {
		s, err := Listen(strings.TrimPrefix(last, helperDir), "helper", time.Minute)
		if err != nil {
			os.Exit(1)
		}
		if err := s.Serve(context.Background()); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestUpStartsADetachedWatcher(t *testing.T) {
	ctx, dir := context.Background(), shortDir(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewStarter(dir, "v1", self, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	// The test never makes a unit of the real service manager.
	s.SystemdRun, s.Launch.Args = "", []string{helperDir + dir}
	t.Cleanup(func() { _, _ = Ask(ctx, dir, "v1", "stop") })

	if err := s.Up(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := Ask(ctx, dir, "v1", "status")
	if err != nil || st.Version != "helper" || st.PID == os.Getpid() {
		t.Fatalf("status: %+v %v", st, err)
	}
	if err := s.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if again, err := Ask(ctx, dir, "v1", "status"); err != nil || again.PID != st.PID {
		t.Fatalf("a second watcher: %+v %v", again, err)
	}
}

func TestUpStartsOneWatcherForManyClients(t *testing.T) {
	dir := shortDir(t)
	var mu sync.Mutex
	starts := 0
	s := &Starter{Dir: dir, Version: "v1", Wait: 5 * time.Second, SystemdRun: "systemd-run",
		run: func(_ context.Context, l Launch, wait bool) error {
			// A host with no user session refuses systemd-run.
			if wait {
				return errors.New("no user session")
			}
			mu.Lock()
			starts++
			mu.Unlock()
			serve(t, dir, time.Minute)
			return nil
		}}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := s.Up(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if starts != 1 {
		t.Fatalf("%d watchers started", starts)
	}
}

func TestUpTellsWhyItFailed(t *testing.T) {
	for want, run := range map[string]func(context.Context, Launch, bool) error{
		"start the watcher: no program": func(context.Context, Launch, bool) error { return errors.New("no program") },
		"did not answer":                func(context.Context, Launch, bool) error { return nil },
	} {
		s := &Starter{Dir: shortDir(t), Wait: 100 * time.Millisecond, run: run}
		if err := s.Up(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestUnitLaunch(t *testing.T) {
	env := SmallEnv([]string{
		"HOME=/h", "PATH=/bin", "XDG_RUNTIME_DIR=/r", "https_proxy=http://u:pw@p",
		"FORGEJO_TOKEN=secret", "CLAUDECODE=1", "broken",
	})
	kept := []string{"HOME=/h", "PATH=/bin", "XDG_RUNTIME_DIR=/r", "https_proxy=http://u:pw@p"}
	if !slices.Equal(env, kept) {
		t.Fatalf("env: %v", env)
	}
	got := unit("/usr/bin/systemd-run", Launch{Path: "/vcs", Args: []string{"watcher", "run"}, Dir: "/h", Env: env})
	want := []string{"--user", "--quiet", "--collect", "--working-directory=/h",
		"--setenv=HOME", "--setenv=PATH", "--setenv=XDG_RUNTIME_DIR", "--setenv=https_proxy",
		"--", "/vcs", "watcher", "run"}
	if got.Path != "/usr/bin/systemd-run" || !slices.Equal(got.Args, want) || !slices.Equal(got.Env, env) {
		t.Fatalf("launch: %+v", got)
	}
}
