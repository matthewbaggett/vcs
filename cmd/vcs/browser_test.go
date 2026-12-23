package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// openBrowser starts xdg-open with the address as its one argument.
func TestOpenBrowser(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("this test stands in for xdg-open")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$#\" \"$@\" > " + log + ".tmp\n/bin/mv " + log + ".tmp " + log + "\n"
	if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", ":99")
	t.Setenv("WAYLAND_DISPLAY", "")
	const page = "https://github.com/settings/tokens/new?description=vcs&scopes=repo,workflow"
	if err := openBrowser(page); err != nil {
		t.Fatal(err)
	}
	var got []byte
	for i := 0; i < 200 && len(got) == 0; i++ {
		time.Sleep(10 * time.Millisecond)
		got, _ = os.ReadFile(log)
	}
	if string(got) != "1\n"+page+"\n" {
		t.Errorf("xdg-open got %q", got)
	}
	t.Setenv("DISPLAY", "")
	if err := openBrowser(page); err == nil {
		t.Error("a browser opened with no display")
	}
}
