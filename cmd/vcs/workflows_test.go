package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A job with no limit holds the runner for hours when a step stalls.
func TestWorkflowsLimitEachJob(t *testing.T) {
	files, err := filepath.Glob("../../.forgejo/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflow: %v", err)
	}
	// Each job runs on a runner, so the two counts must match.
	runs := regexp.MustCompile(`(?m)^    runs-on:`)
	limits := regexp.MustCompile(`(?m)^    timeout-minutes:`)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if r, l := len(runs.FindAll(data, -1)), len(limits.FindAll(data, -1)); r != l {
			t.Errorf("%s: %d jobs, %d with timeout-minutes", filepath.Base(f), r, l)
		}
	}
}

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
