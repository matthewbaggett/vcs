package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestImagePushKeepsAnOldBuildOffDev(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script runs in the Linux job")
	}
	for _, c := range []struct {
		name     string
		floating string
		head     string
		fails    bool
		pushed   string
	}{
		{"the head of main", "dev", "new", false, "push i:dev-v\npush i:dev\n"},
		{"an old commit", "dev", "newer", false, "push i:dev-v\n"},
		{"no head of main", "dev", "", true, "push i:dev-v\n"},
		{"a release", "latest", "", false, "push i:dev-v\npush i:latest\n"},
	} {
		// git and docker here are stand-ins. git prints the head, and docker records its call.
		bin := t.TempDir()
		log := filepath.Join(bin, "log")
		for name, body := range map[string]string{
			"git":    "printf '%s' \"$HEAD_LINE\"\n",
			"docker": "echo \"$*\" >>\"$LOG\"\n",
		} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		line := ""
		if c.head != "" {
			line = c.head + "\trefs/heads/main"
		}
		cmd := exec.CommandContext(t.Context(), "bash", "../../.forgejo/scripts/image-push.sh")
		cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "LOG=" + log, "HEAD_LINE=" + line,
			"IMAGE=i", "VERSION=dev-v", "FLOATING=" + c.floating, "GITHUB_SHA=new", "WAIT=0"}
		out, err := cmd.CombinedOutput()
		got, readErr := os.ReadFile(log)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if (err != nil) != c.fails || string(got) != c.pushed {
			t.Errorf("%s: %v pushed %q: %s", c.name, err, strings.TrimSpace(string(got)), out)
		}
	}
}
