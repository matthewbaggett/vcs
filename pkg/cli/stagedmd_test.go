package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matthewbaggett/vale/v3/pkg/vale"

	"git.grey.ooo/packages/vcs/pkg/lint"
)

// These tests run `vcs git commit` in a real repository. They cover the step that lints the
// staged Markdown with Vale, which reads the index and not the working tree.

type stagedRepo struct {
	t   *testing.T
	dir string
}

func newStagedRepo(t *testing.T, withVale bool) *stagedRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_COMMON_DIR"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range map[string]string{
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null",
		"AGENT_STANDARDS_WIRING_GUARD": "",
	} {
		t.Setenv(k, v)
	}
	r := &stagedRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "fix/staged-markdown")
	// The styles are YAML. The test must not depend on an installed yamllint.
	r.write(".vcs.toml", "[checks]\nyamllint = \"off\"\n")
	if withVale {
		r.write(".vale.ini", "StylesPath = styles\nMinAlertLevel = suggestion\n[*.md]\nBasedOnStyles = Test\n")
		r.write("styles/Test/Foobar.yml", "extends: existence\nmessage: \"Avoid '%s'.\"\nlevel: error\ntokens:\n  - foobar\n")
	}
	return r
}

func (r *stagedRepo) git(args ...string) {
	r.t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", r.dir}, args...)...).CombinedOutput(); err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func (r *stagedRepo) write(path, text string) {
	r.t.Helper()
	p := filepath.Join(r.dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// commit runs `vcs git commit` and returns the exit code and the whole output.
func (r *stagedRepo) commit(newVale func(string) (*lint.Vale, error)) (int, string) {
	r.t.Helper()
	var buf bytes.Buffer
	env := Env{
		Stdout: &buf, Stderr: &buf, Getenv: os.Getenv, NewVale: newVale,
		Exec: func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) int {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Dir, cmd.Stdout, cmd.Stderr = r.dir, stdout, stderr
			if err := cmd.Run(); err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					return ee.ExitCode()
				}
				fprintf(stderr, "vcs: %v\n", err)
				return 1
			}
			return 0
		},
	}
	code := Run(context.Background(), []string{"git", "commit", "-m", "Add the page"}, env)
	return code, buf.String()
}

func realVale(config string) (*lint.Vale, error) {
	return lint.NewVale(vale.Options{ConfigPath: config})
}

func TestStagedMarkdownWithAFindingExits65(t *testing.T) {
	r := newStagedRepo(t, true)
	r.write("doc.md", "A foobar here.\n")
	r.git("add", "-A")
	code, out := r.commit(realVale)
	if code != ExitLint {
		t.Fatalf("exit %d, want %d\n%s", code, ExitLint, out)
	}
	if !strings.Contains(out, "vcs: lint: doc.md:1:") || !strings.Contains(out, "Avoid 'foobar'") {
		t.Errorf("the finding is missing from the output:\n%s", out)
	}
	if !strings.Contains(out, "vcs set none of these rules") {
		t.Errorf("the note about the source of the rules is missing:\n%s", out)
	}
}

func TestStagedMarkdownThatIsCleanPasses(t *testing.T) {
	r := newStagedRepo(t, true)
	r.write("doc.md", "A clean page.\n")
	r.git("add", "-A")
	code, out := r.commit(realVale)
	if code != ExitOK {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "check staged-markdown: ok (1 file(s))") {
		t.Errorf("no ok line:\n%s", out)
	}
}

func TestStagedMarkdownLintsTheIndexNotTheWorkingTree(t *testing.T) {
	r := newStagedRepo(t, true)
	r.write("doc.md", "A foobar here.\n")
	r.git("add", "-A")
	r.write("doc.md", "A clean page.\n") // fixed in the working tree, but not staged
	if code, out := r.commit(realVale); code != ExitLint {
		t.Fatalf("exit %d, want %d: the staged text has a finding\n%s", code, ExitLint, out)
	}
	r.git("add", "doc.md")
	if code, out := r.commit(realVale); code != ExitOK {
		t.Fatalf("exit %d, want 0 after staging the fix\n%s", code, out)
	}
}

func TestStagedMarkdownNeedsAValeIni(t *testing.T) {
	r := newStagedRepo(t, false)
	r.write("doc.md", "A foobar here.\n")
	r.git("add", "-A")
	code, out := r.commit(realVale)
	if code != ExitOK || !strings.Contains(out, "staged-markdown: skipped (no .vale.ini)") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestStagedFilesThatAreNotMarkdownPass(t *testing.T) {
	r := newStagedRepo(t, true)
	r.write("notes.txt", "A foobar here.\n")
	r.git("add", "-A")
	r.git("rm", "-q", "--cached", ".vale.ini", "styles/Test/Foobar.yml")
	r.write(".vale.ini", "StylesPath = styles\n[*.md]\nBasedOnStyles = Test\n")
	r.git("add", ".vale.ini")
	code, out := r.commit(realVale)
	if code != ExitOK || !strings.Contains(out, "staged-markdown: skipped (no staged Markdown)") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestAValeThatCannotRunExits65(t *testing.T) {
	r := newStagedRepo(t, true)
	r.write("doc.md", "A clean page.\n")
	r.git("add", "-A")
	t.Run("it cannot start", func(t *testing.T) {
		code, out := r.commit(func(string) (*lint.Vale, error) { return nil, errors.New("boom") })
		if code != ExitLint || !strings.Contains(out, "Vale cannot start: boom") {
			t.Fatalf("exit %d\n%s", code, out)
		}
	})
	t.Run("a style is missing", func(t *testing.T) {
		r.write(".vale.ini", "StylesPath = styles\n[*.md]\nBasedOnStyles = NoSuchStyle\n")
		r.git("add", ".vale.ini")
		code, out := r.commit(realVale)
		if code != ExitLint {
			t.Fatalf("exit %d, want %d: a Vale that fails must not pass\n%s", code, ExitLint, out)
		}
	})
}

func TestAnUnbuiltValeSkipsTheStep(t *testing.T) {
	r := newStagedRepo(t, true)
	r.write("doc.md", "A foobar here.\n")
	r.git("add", "-A")
	code, out := r.commit(nil)
	if code != ExitOK || !strings.Contains(out, "this build has no Vale") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}
