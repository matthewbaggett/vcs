package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Stages are the hooks that check something. The post-* hooks do not.
var Stages = []string{"pre-commit", "commit-msg", "pre-push"}

// ErrNotRun says that hk.pkl is there but hk did not read it, so the list is a guess.
var ErrNotRun = errors.New("found, not run")

// Hook is one stage and the names of its steps.
type Hook struct {
	Name  string   `json:"name"`
	Steps []string `json:"steps"`
}

// HK is what vcs knows about hk.pkl.
type HK struct {
	// Source is hk when hk listed the plan, or scan when vcs only read the text.
	Source string `json:"source"`
	Hooks  []Hook `json:"hooks"`
	// Steps holds the step names of a scan. A scan cannot tell which hook runs a step.
	Steps []string `json:"steps,omitempty"`
}

// run executes a program in dir that must answer within a minute.
func run(ctx context.Context, dir, name string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	return runEnv(ctx, dir, nil, name, args...)
}

// runEnv executes a program in dir with extra variables. Stdin stays closed, because hk waits on
// an open stdin in a pre-push run. The HK_SKIP variables would hide steps or a whole hook, so
// they go. A GIT_DIR or GIT_WORK_TREE value would point git at another repository, so they go too.
func runEnv(ctx context.Context, dir string, extra []string, name string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "HK_SKIP_") || strings.HasPrefix(e, "GIT_DIR=") || strings.HasPrefix(e, "GIT_WORK_TREE=")
	}), extra...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	return out.String(), errs.String(), err
}

// findHK returns the hk program. The hk that mise pins for the project wins over the one on
// PATH, because a project can need a newer hk than the machine has.
func findHK(ctx context.Context, root string) (string, bool) {
	out, _, err := run(ctx, root, "mise", "which", "hk")
	if p := strings.TrimSpace(out); err == nil && p != "" {
		return p, true
	}
	p, err := exec.LookPath("hk")
	return p, err == nil
}

// LoadHK lists the hooks of hk.pkl in root. It returns nil and no error when there is no
// hk.pkl. It returns a scan with an error that wraps ErrNotRun when hk cannot read the file.
// It runs no step.
func LoadHK(ctx context.Context, root string, stages ...string) (*HK, error) {
	if len(stages) == 0 {
		stages = Stages
	}
	text, err := os.ReadFile(filepath.Join(root, "hk.pkl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	hk, ok := findHK(ctx, root)
	if !ok {
		return scan(string(text)), fmt.Errorf("hk.pkl %w: hk is not installed. Run: mise install", ErrNotRun)
	}
	res := &HK{Source: "hk", Hooks: []Hook{}}
	for _, stage := range stages {
		args := []string{"run", stage}
		if stage == "commit-msg" {
			args = append(args, os.DevNull)
		}
		// --all keeps the plan free of git ranges. The step list does not depend on the files.
		out, errs, err := run(ctx, root, hk, append(args, "--plan", "--json", "--all")...)
		if err != nil {
			if strings.Contains(errs, "Hook '"+stage+"' not found") {
				continue
			}
			return scan(string(text)), fmt.Errorf("hk.pkl %w: hk run %s failed: %s", ErrNotRun, stage, reason(errs, err))
		}
		var plan struct {
			Steps []struct {
				Name string `json:"name"`
			} `json:"steps"`
		}
		if err := json.Unmarshal([]byte(out), &plan); err != nil {
			return scan(string(text)), fmt.Errorf("hk.pkl %w: the plan of %s is not JSON: %w", ErrNotRun, stage, err)
		}
		h := Hook{Name: stage, Steps: []string{}}
		for _, s := range plan.Steps {
			h.Steps = append(h.Steps, s.Name)
		}
		res.Hooks = append(res.Hooks, h)
	}
	return res, nil
}

// reason joins the error text of hk on one line. It drops the source location at the end.
func reason(text string, err error) string {
	text, _, _ = strings.Cut(text, "Location:")
	if line := strings.Join(strings.Fields(text), " "); line != "" {
		return line
	}
	return err.Error()
}

var (
	commentRe = regexp.MustCompile(`(?m)^\s*//.*$`)
	// A quoted key that opens a block, or takes a new object or a built-in, is a hook or a step.
	keyRe = regexp.MustCompile(`\["([^"]+)"\]\s*(?:\{|=\s*(?:new\b|\(|Builtins\.))`)
)

// scan reads names from the text of hk.pkl. Pkl is a language, so this is only a hint.
func scan(text string) *HK {
	res := &HK{Source: "scan", Hooks: []Hook{}}
	seen := map[string]bool{}
	for _, m := range keyRe.FindAllStringSubmatch(commentRe.ReplaceAllString(text, ""), -1) {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		switch {
		case slices.Contains(Stages, name):
			res.Hooks = append(res.Hooks, Hook{Name: name, Steps: []string{}})
		case name != "check" && name != "fix" && !strings.HasPrefix(name, "post-"):
			res.Steps = append(res.Steps, name)
		}
	}
	return res
}

// Files lists the hook programs of a checkout: each executable file in hooksDir, then
// scripts/vcs-checks.sh. It skips the examples that git ships. An empty hooksDir reads nothing.
func Files(root, hooksDir string) ([]string, error) {
	out := []string{}
	if hooksDir != "" {
		if !filepath.IsAbs(hooksDir) {
			hooksDir = filepath.Join(root, hooksDir)
		}
		entries, err := os.ReadDir(hooksDir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			p := filepath.Join(hooksDir, e.Name())
			st, err := os.Stat(p)
			if err != nil || st.IsDir() || st.Mode()&0o111 == 0 || strings.HasSuffix(e.Name(), ".sample") {
				continue
			}
			if rel, err := filepath.Rel(root, p); err == nil && filepath.IsLocal(rel) {
				p = rel
			}
			out = append(out, p)
		}
	}
	const checks = "scripts/vcs-checks.sh"
	if _, err := os.Stat(filepath.Join(root, checks)); err == nil {
		out = append(out, checks)
	}
	return out, nil
}
