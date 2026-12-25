package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/lint"
)

// wordChecker finds the word "foobar".
type wordChecker struct{}

func (wordChecker) Name() string { return "lexi" }

func (wordChecker) Check(text string) ([]lint.Finding, error) {
	var out []lint.Finding
	for i, l := range strings.Split(text, "\n") {
		if c := strings.Index(l, "foobar"); c >= 0 {
			out = append(out, lint.Finding{Checker: "lexi", Line: i + 1, Column: c + 1, Rule: "word", Message: "no foobar"})
		}
	}
	return out, nil
}

func lintRun(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	env := Env{
		Stdout: &buf, Stderr: &buf, Stdin: strings.NewReader(stdin), Getenv: func(string) string { return "" },
		Checkers: []lint.Checker{wordChecker{}},
		Exec: func(ctx context.Context, name string, a []string, stdout, stderr io.Writer) int {
			cmd := exec.CommandContext(ctx, name, a...)
			cmd.Stdout, cmd.Stderr = stdout, stderr
			if err := cmd.Run(); err != nil {
				return 1
			}
			return 0
		},
	}
	code := Run(context.Background(), append([]string{"lint"}, args...), env)
	return code, buf.String()
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLintText(t *testing.T) {
	if code, out := lintRun(t, "A clean body.\n", "text"); code != ExitOK || !strings.Contains(out, "vcs: lint text: ok") {
		t.Errorf("clean: %d %q", code, out)
	}
	if code, out := lintRun(t, "A foobar body.\n", "text"); code != ExitLint || !strings.Contains(out, "no foobar") {
		t.Errorf("finding: %d %q", code, out)
	}
	if code, _ := lintRun(t, "A body.\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n", "text"); code != ExitLint {
		t.Errorf("credit line: %d", code)
	}
	if code, _ := lintRun(t, "", "text", "extra"); code != ExitUsage {
		t.Errorf("argument: %d", code)
	}
}

func TestLintFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	put(t, "clean.md", "A clean page.\n")
	put(t, "docs/bad.md", "A foobar page.\n")
	put(t, "docs/.hidden/bad.md", "A foobar page.\n")
	put(t, "notes.txt", "foobar\n")

	if code, out := lintRun(t, "", "files", "clean.md"); code != ExitOK || !strings.Contains(out, "ok (1 file(s))") {
		t.Errorf("clean: %d %q", code, out)
	}
	code, out := lintRun(t, "", "files", "docs")
	if code != ExitLint || !strings.Contains(out, filepath.Join("docs", "bad.md")+":1:3: no foobar") || strings.Contains(out, ".hidden") {
		t.Errorf("directory: %d %q", code, out)
	}
	if code, out := lintRun(t, "", "files", "notes.txt"); code != ExitLint {
		t.Errorf("a named file of any kind is checked: %d %q", code, out)
	}
	if code, _ := lintRun(t, "", "files", "missing.md"); code != ExitFail {
		t.Errorf("missing path: %d", code)
	}
}

// With no path, the verb checks the Markdown that git tracks, and nothing else.
func TestLintFilesTracked(t *testing.T) {
	r := newStagedRepo(t, false)
	t.Chdir(r.dir)
	if code, out := lintRun(t, "", "files"); code != ExitOK || !strings.Contains(out, "skipped (no Markdown)") {
		t.Errorf("empty: %d %q", code, out)
	}
	r.write("tracked.md", "A foobar page.\n")
	r.git("add", "tracked.md")
	r.write("loose.md", "A foobar page.\n")
	code, out := lintRun(t, "", "files")
	if code != ExitLint || !strings.Contains(out, "tracked.md:1:3") || strings.Contains(out, "loose.md") {
		t.Errorf("tracked: %d %q", code, out)
	}
}

func TestLintStaged(t *testing.T) {
	r := newStagedRepo(t, true)
	t.Chdir(r.dir)
	r.write("doc.md", "A foobar here.\n")
	r.git("add", "-A")
	var buf bytes.Buffer
	env := Env{
		Stdout: &buf, Stderr: &buf, Getenv: os.Getenv, NewVale: realVale,
		Exec: func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) int {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stdout, cmd.Stderr = stdout, stderr
			if err := cmd.Run(); err != nil {
				return 1
			}
			return 0
		},
	}
	code := Run(context.Background(), []string{"lint", "staged"}, env)
	if code != ExitLint || !strings.Contains(buf.String(), "vcs: lint: doc.md:1:") {
		t.Errorf("staged: %d %q", code, buf.String())
	}
	t.Chdir(t.TempDir())
	if code, out := lintRun(t, "", "staged"); code != ExitFail || !strings.Contains(out, "not in a git work tree") {
		t.Errorf("outside a repo: %d %q", code, out)
	}
}

// The inclusive-language check runs on the staged content, with or without a .vale.ini.
func TestLintStagedRunsTheLanguageCheck(t *testing.T) {
	r := newStagedRepo(t, false)
	t.Chdir(r.dir)
	if code, out := lintRun(t, "", "staged"); code != ExitOK || !strings.Contains(out, "skipped (no staged Markdown)") {
		t.Errorf("nothing staged: %d %q", code, out)
	}
	r.write("doc.md", "A foobar page.\n")
	r.git("add", "doc.md")
	r.write("doc.md", "A clean page.\n")
	code, out := lintRun(t, "", "staged")
	if code != ExitLint || !strings.Contains(out, "doc.md:1:3: no foobar") {
		t.Errorf("staged: %d %q", code, out)
	}
	r.git("add", "doc.md")
	if code, out := lintRun(t, "", "staged"); code != ExitOK || !strings.Contains(out, "lint staged: ok (1 file(s))") {
		t.Errorf("clean: %d %q", code, out)
	}
}

// The old names still run, but the help list and the command pages leave them out.
func TestLintReplacesTheOldNamesInTheLists(t *testing.T) {
	for _, n := range []string{"lexi", "alex", "vale"} {
		if _, ok := Find(n, ""); !ok {
			t.Errorf("%s is gone", n)
		}
		if _, ok := Pages()[n+".md"]; ok {
			t.Errorf("%s has a command page", n)
		}
		for _, listedNoun := range nouns() {
			if listedNoun == n {
				t.Errorf("%s is in the help list", n)
			}
		}
	}
}

func TestLintRulesWhyAllow(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	code, out := lintRun(t, "", "rules")
	if code != ExitOK || !strings.Contains(out, "lexi\tretext-equality\terror\t(built in)") {
		t.Errorf("rules: %d %q", code, out)
	}
	if code, out := lintRun(t, "", "why", "her-him"); code != ExitOK || !strings.Contains(out, "vcs lint allow her-him") {
		t.Errorf("why: %d %q", code, out)
	}
	if code, out := lintRun(t, "", "why", "no-such-rule"); code != ExitFail || !strings.Contains(out, "no rule") {
		t.Errorf("unknown rule: %d %q", code, out)
	}
	if code, out := lintRun(t, "", "allow", "hostname", "--by-agent"); code != ExitOK || !strings.Contains(out, "added \"hostname\"") {
		t.Errorf("allow: %d %q", code, out)
	}
	if code, out := lintRun(t, "", "allow", "hostname", "--by-agent"); code != ExitOK || !strings.Contains(out, "already has") {
		t.Errorf("allow again: %d %q", code, out)
	}
	if code, _ := lintRun(t, "", "allow", " ", "--by-agent"); code != ExitFail {
		t.Errorf("empty entry: %d", code)
	}
	for _, args := range [][]string{{"rules", "x"}, {"why"}, {"allow"}, {"allow", "a", "b"}} {
		if code, _ := lintRun(t, "", args...); code != ExitUsage {
			t.Errorf("%v: %d", args, code)
		}
	}
}

// An agent cannot add an exception without the flag, whatever it says about itself.
func TestLintAllowAsksAnAgentForTheFlag(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, args := range [][]string{{"allow", "word"}, {"allow", "word", "--caller", "human"}} {
		if code, out := lintRun(t, "", args...); code != ExitFail || !strings.Contains(out, "--by-agent") {
			t.Errorf("%v: %d %q", args, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".vcs.toml")); err == nil {
		t.Error("a refused run wrote the file")
	}
	var buf bytes.Buffer
	person := Env{Stdout: &buf, Stderr: &buf, IsTerminal: true, Getenv: func(string) string { return "" }}
	if code := Run(context.Background(), []string{"lint", "allow", "word"}, person); code != ExitOK {
		t.Errorf("a person at a terminal: %d %q", code, buf.String())
	}
}
