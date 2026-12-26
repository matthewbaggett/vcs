package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A bare action name makes the runner fetch it from github.com, and a job then fails when the
// runner cannot reach that host.
func TestWorkflowsNameEachActionInFull(t *testing.T) {
	files, err := filepath.Glob("../../.forgejo/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflow: %v", err)
	}
	uses := regexp.MustCompile(`(?m)^\s*(?:- )?uses:\s*(\S+)`)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range uses.FindAllStringSubmatch(string(data), -1) {
			a := m[1]
			if !strings.HasPrefix(a, "./") && (!strings.HasPrefix(a, "https://") || strings.HasPrefix(a, "https://github.com/")) {
				t.Errorf("%s: %s", filepath.Base(f), a)
			}
		}
	}
}
