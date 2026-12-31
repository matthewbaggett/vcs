// Package scenario runs the built vcs binary on a fixed offline scenario.
//
// Each run builds a throwaway git repository with a local bare repository as its push target. It
// then runs the verbs that need no forge, one step at a time, and records the arguments, the
// output, and the exit code of each. The offline tests assert on the steps. The behaviour report
// prints them. So the test and the report always cover the same verbs.
//
// The scenario needs no token and no network. The origin address of the work repository names a
// forge host, but the push address points at the local bare repository, so no step reaches out.
package scenario

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Step is one run of the binary.
type Step struct {
	Title string   // names the step. It is unique, and it is the key that the report compares
	Dir   string   // "work" (the default) or "plain", a folder that is not a repository
	Args  []string // the arguments of vcs. "<work>" and "<plain>" stand for the two folders
	Stdin string
	Setup func(r *Rig) error // runs before the step, with plain git
	Exit  int                // the exit code that a test expects
	Want  string             // text that the output must hold. A test checks it
}

// Result is what one step printed.
type Result struct {
	Step
	Stdout, Stderr string
	Code           int
}

// Rig is the scratch space of one run.
type Rig struct {
	Root, Work, Bare, Plain string
	Config                  string // VCS_CONFIG_DIR
	bin                     string
	env                     []string
}

// NewRig builds the repositories. The caller removes Root when it is done.
func NewRig(bin string) (*Rig, error) {
	root, err := os.MkdirTemp("", "vcs-scenario")
	if err != nil {
		return nil, err
	}
	// A macOS temporary folder is a link. Git prints the real path, so use the real one.
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	r := &Rig{
		Root: root, Work: filepath.Join(root, "work"), Bare: filepath.Join(root, "remote.git"),
		Plain: filepath.Join(root, "plain"), Config: filepath.Join(root, "config"), bin: bin,
	}
	r.env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Join(root, "home"), "LC_ALL=C",
		"VCS_CONFIG_DIR=" + r.Config, "VCS_CALLER=agent", "VCS_NO_KEYRING=1",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		// No editor opens for a merge, no prompt waits, and git can only reach a local path.
		"GIT_EDITOR=true", "GIT_MERGE_AUTOEDIT=no", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=file",
	}
	for _, d := range []string{r.Plain, r.Config, filepath.Join(root, "home")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	if err := r.Git(root, "init", "-q", "-b", "main", "--bare", r.Bare); err != nil {
		return nil, err
	}
	if err := r.Git(root, "init", "-q", "-b", "main", r.Work); err != nil {
		return nil, err
	}
	for _, args := range [][]string{
		{"remote", "add", "origin", "https://git.grey.ooo/example/demo.git"},
		{"config", "remote.origin.pushurl", r.Bare},
	} {
		if err := r.Git(r.Work, args...); err != nil {
			return nil, err
		}
	}
	if err := r.Write("file.txt", "one\n"); err != nil {
		return nil, err
	}
	if err := r.Commit("Start the repo"); err != nil {
		return nil, err
	}
	for _, args := range [][]string{
		{"push", "-q", "origin", "main"},
		{"update-ref", "refs/remotes/origin/main", "main"},
	} {
		if err := r.Git(r.Work, args...); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// Close removes the scratch space.
func (r *Rig) Close() { _ = os.RemoveAll(r.Root) }

// Git runs plain git in a directory.
func (r *Rig) Git(dir string, args ...string) error {
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = r.env
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return nil
}

// Write writes a file of the work repository and stages it.
func (r *Rig) Write(name, text string) error {
	p := filepath.Join(r.Work, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		return err
	}
	return r.Git(r.Work, "add", name)
}

// Commit makes a commit with plain git and no hooks, for the set-up of a step.
func (r *Rig) Commit(msg string) error {
	return r.Git(r.Work, "-c", "core.hooksPath=/dev/null", "commit", "-q", "--allow-empty", "-m", msg)
}

// Run runs each step in order and returns the results. A set-up that fails stops the run.
func Run(bin string, steps []Step) ([]Result, error) {
	r, err := NewRig(bin)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var out []Result
	for _, s := range steps {
		if s.Setup != nil {
			if err := s.Setup(r); err != nil {
				return out, fmt.Errorf("set-up of %q: %w", s.Title, err)
			}
		}
		res, err := r.run(s)
		if err != nil {
			return out, fmt.Errorf("step %q: %w", s.Title, err)
		}
		out = append(out, res)
	}
	return out, nil
}

func (r *Rig) run(s Step) (Result, error) {
	dir := r.Work
	if s.Dir == "plain" {
		dir = r.Plain
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	args := make([]string, len(s.Args))
	for i, a := range s.Args {
		args[i] = strings.ReplaceAll(strings.ReplaceAll(a, "<work>", r.Work), "<plain>", r.Plain)
	}
	cmd := exec.CommandContext(ctx, r.bin, args...)
	cmd.Dir, cmd.Env = dir, r.env
	cmd.Stdin = strings.NewReader(s.Stdin)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	code := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return Result{}, err
		}
		code = ee.ExitCode()
	}
	for i := range args {
		args[i] = r.clean(args[i])
	}
	s.Args = args
	return Result{Step: s, Stdout: r.clean(so.String()), Stderr: r.clean(se.String()), Code: code}, nil
}

var sha = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)

// clean makes the output of two runs equal. It replaces the scratch path and each commit hash.
// A match with a digit is a hash. A match of letters only could be a word, so it counts as a
// hash only when it starts a real commit hash of the work repository. A hash can hold letters
// only, and an unmasked one made two runs differ.
func (r *Rig) clean(s string) string {
	return maskHashes(strings.ReplaceAll(s, r.Root, "<tmp>"), r.commitHashes)
}

// maskHashes replaces each hash in s with "<sha>". It calls hashes at most once, and only when s
// holds a match of letters only.
func maskHashes(s string, hashes func() []string) string {
	var known []string
	return sha.ReplaceAllStringFunc(s, func(m string) string {
		if strings.ContainsAny(m, "0123456789") {
			return "<sha>"
		}
		if known == nil {
			known = hashes()
		}
		for _, h := range known {
			if strings.HasPrefix(h, m) {
				return "<sha>"
			}
		}
		return m
	})
}

// commitHashes lists the full hash of each object in the work repository, a commit that no
// branch holds any more included. A step can delete a branch, and then its commit is not in
// `git log --all`, but the output of that step still names it. The list is empty and non-nil
// when git fails, so the caller asks once.
func (r *Rig) commitHashes() []string {
	cmd := exec.CommandContext(context.Background(), "git", "-C", r.Work, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")
	cmd.Env = r.env
	out, err := cmd.Output()
	if err != nil {
		return []string{}
	}
	return append([]string{}, strings.Fields(string(out))...)
}

// Display is the command line of a step, with the scratch path made stable.
func (r Result) Display() string {
	parts := []string{"vcs"}
	for _, a := range r.Args {
		parts = append(parts, quote(a))
	}
	return strings.Join(parts, " ")
}

func quote(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\n\"'$") {
		return a
	}
	return "'" + strings.ReplaceAll(strings.ReplaceAll(a, "\n", `\n`), "'", `'\''`) + "'"
}
