//go:build !windows

package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWatcherVerbs(t *testing.T) {
	// A socket path has a small size limit, so the folder has a short name.
	dir, err := os.MkdirTemp("", "w")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		env := Env{Stdout: &out, Stderr: &errb, Version: "v9", Getenv: func(k string) string {
			if k == "XDG_RUNTIME_DIR" {
				return dir
			}
			return ""
		}}
		code := Run(context.Background(), append([]string{"watcher"}, args...), env)
		return code, out.String(), errb.String()
	}

	if code, _, errs := run("status"); code != ExitFail || !strings.Contains(errs, "no watcher runs") {
		t.Fatalf("status with none: %d %q", code, errs)
	}
	if code, out, _ := run("stop"); code != ExitOK || out != "ok\n" {
		t.Fatalf("stop with none: %d %q", code, out)
	}
	done := make(chan int, 1)
	go func() {
		code, _, _ := run("run")
		done <- code
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		code, out, _ := run("status")
		if code == ExitOK && strings.HasPrefix(out, "version\tv9\n") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no status: %d %q", code, out)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code, _, errs := run("run"); code != ExitFail || !strings.Contains(errs, "already runs") {
		t.Fatalf("second run: %d %q", code, errs)
	}
	if code, out, _ := run("stop"); code != ExitOK || out != "ok\n" {
		t.Fatalf("stop: %d %q", code, out)
	}
	select {
	case code := <-done:
		if code != ExitOK {
			t.Fatalf("run: %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not end")
	}
	if code, _, _ := run("status", "extra"); code != ExitUsage {
		t.Fatalf("usage: %d", code)
	}
}
