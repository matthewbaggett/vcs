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
)

// checkRepo is a real repo on main, with one commit on topic that adds file.
func checkRepo(t *testing.T, file, message string) func(vars map[string]string, args ...string) (int, string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_DIR="+filepath.Join(dir, ".git"), "GIT_WORK_TREE="+dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "base")
	git("checkout", "-q", "-b", "topic")
	writeFile(t, filepath.Join(dir, file), "x\n", 0o644)
	git("add", ".")
	git("commit", "-q", "-m", message)
	return func(vars map[string]string, args ...string) (int, string) {
		var out bytes.Buffer
		env := Env{
			Stdout: &out, Stderr: &out, Getenv: func(k string) string { return vars[k] },
			Exec: func(ctx context.Context, name string, a []string, stdout, stderr io.Writer) int {
				cmd := exec.CommandContext(ctx, name, append([]string{"--git-dir", filepath.Join(dir, ".git"), "--work-tree", dir}, a...)...)
				cmd.Stdout, cmd.Stderr = stdout, stderr
				if cmd.Run() != nil {
					return 1
				}
				return 0
			},
		}
		return Run(context.Background(), append([]string{"check"}, args...), env), out.String()
	}
}

// The rows of check-pr-screenshots.test.sh.
func TestCheckScreenshots(t *testing.T) {
	pinned := "![x](https://git.example/o/r/raw/commit/0123456789abcdef/docs/a.png)"
	for _, c := range []struct {
		name, file, body, labels, assets string
		want                             int
		text                             string
	}{
		{"backend", "src/Foo.php", "", "", "", ExitOK, "exempt"},
		{"tests", "tests/AThing.php", "", "", "", ExitOK, "exempt"},
		{"no proof", "app/templates/a.twig", "text only", "", "0", ExitFail, "  app/templates/a.twig"},
		{"pinned", "app/templates/a.twig", pinned, "", "", ExitOK, "commit-pinned"},
		{"branch link", "app/templates/a.twig", "![x](https://git.example/o/r/raw/branch/b/docs/a.png)", "", "", ExitFail, "no screenshots"},
		{"attachment", "app/templates/a.twig", "/attachments/12345678-1234-1234-1234-123456789abc", "", "", ExitOK, "attachment found"},
		{"asset count", "app/templates/a.twig", "", "", "2", ExitOK, "2 pull request attachment(s)"},
		{"label", "app/templates/a.twig", "", "bug\nno-visual-change", "", ExitOK, "skipped"},
		{"flat assets", "assets/controllers/x_controller.js", "", "", "", ExitFail, "no screenshots"},
	} {
		run := checkRepo(t, c.file, "c")
		code, out := run(map[string]string{"PR_BODY": c.body, "PR_LABELS": c.labels, "PR_ASSET_COUNT": c.assets}, "screenshots", "main", "topic")
		if code != c.want || !strings.Contains(out, c.text) {
			t.Errorf("%s: code %d, out %q", c.name, code, out)
		}
	}
	run := checkRepo(t, "web/a.css", "c")
	if code, _ := run(map[string]string{"VISUAL_PATHS_RE": "^web/"}, "screenshots", "main", "topic"); code != ExitFail {
		t.Errorf("own pattern: %d", code)
	}
	if code, out := run(map[string]string{"VISUAL_PATHS_RE": "("}, "screenshots", "main", "topic"); code != ExitFail || !strings.Contains(out, "regular expression") {
		t.Errorf("bad pattern: %d %q", code, out)
	}
	if code, _ := run(nil, "screenshots", "nope", "topic"); code != ExitFail {
		t.Errorf("bad ref: %d", code)
	}
	if code, _ := run(nil, "screenshots", "main"); code != ExitUsage {
		t.Errorf("one ref: %d", code)
	}
}

func TestCheckAttribution(t *testing.T) {
	run := checkRepo(t, "a.txt", "Add a file")
	if code, out := run(nil, "attribution", "main"); code != ExitOK || out != "check-commit-attribution: no AI-attribution trailer in main..HEAD.\n" {
		t.Errorf("clean: %d %q", code, out)
	}
	run = checkRepo(t, "a.txt", "Add a file\n\nco-authored-by: CLAUDE <noreply@anthropic.com>")
	code, out := run(nil, "attribution", "main", "topic")
	if code != ExitFail || !strings.Contains(out, "FORBIDDEN ATTRIBUTION TRAILER in ") || !strings.Contains(out, "\n  3:co-authored-by: CLAUDE") {
		t.Errorf("trailer: %d %q", code, out)
	}
	if code, _ := run(nil, "attribution", "nope"); code != ExitFail {
		t.Errorf("bad ref: %d", code)
	}
	for _, a := range [][]string{{"attribution", "a", "b", "c"}, {"attribution", "main", "--file", "x"}, {"attribution", "--file="}} {
		if code, _ := run(nil, a...); code != ExitUsage {
			t.Errorf("%v: %d", a, code)
		}
	}
	dir := t.TempDir()
	bad, good := filepath.Join(dir, "bad.md"), filepath.Join(dir, "good.md")
	writeFile(t, bad, "Body.\nSee https://claude.ai/code\n", 0o644)
	writeFile(t, good, "Body.\n", 0o644)
	if code, out := run(nil, "attribution", "--file", bad); code != ExitFail || !strings.HasPrefix(out, "FORBIDDEN ATTRIBUTION TRAILER:\n  2:See https://claude.ai/code\n") {
		t.Errorf("bad file: %d %q", code, out)
	}
	if code, out := run(nil, "attribution", "--file", good); code != ExitOK || !strings.HasPrefix(out, "check-text-attribution: no ") {
		t.Errorf("good file: %d %q", code, out)
	}
	if code, _ := run(nil, "attribution", "--file", filepath.Join(dir, "none")); code != ExitFail {
		t.Errorf("no file: %d", code)
	}
}
