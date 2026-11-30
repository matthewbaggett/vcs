package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	valecli "github.com/matthewbaggett/vale/v3/cli"
)

func runVale(args []string, stdin string) result {
	var out, errOut bytes.Buffer
	code := valecli.Run(args, strings.NewReader(stdin), &out, &errOut)
	return result{code, out.String(), errOut.String()}
}

// A minimal .vale.ini with one error-level rule, so a finding is certain.
func writeValeProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	styles := filepath.Join(dir, "styles", "Test")
	if err := os.MkdirAll(styles, 0o755); err != nil {
		t.Fatal(err)
	}
	rule := "extends: existence\nmessage: \"Avoid '%s'.\"\nlevel: error\ntokens:\n  - foobar\n"
	if err := os.WriteFile(filepath.Join(styles, "Foobar.yml"), []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}
	ini := "StylesPath = styles\nMinAlertLevel = suggestion\n[*.md]\nBasedOnStyles = Test\n"
	if err := os.WriteFile(filepath.Join(dir, ".vale.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte("A foobar here.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// `vcs vale` must match the Vale command line: the same stdout, stderr, and exit code.
func TestValeMatchesTheValeCLI(t *testing.T) {
	dir := writeValeProject(t)
	ini := filepath.Join(dir, ".vale.ini")
	doc := filepath.Join(dir, "doc.md")
	cases := []struct {
		name  string
		args  []string
		stdin string
	}{
		{"finding in a file", []string{"--config=" + ini, doc}, ""},
		{"json output", []string{"--config=" + ini, "--output=JSON", doc}, ""},
		{"line output", []string{"--config=" + ini, "--output=line", doc}, ""},
		{"stdin finding", []string{"--config=" + ini, "--ext=.md"}, "A foobar here.\n"},
		{"stdin clean", []string{"--config=" + ini, "--ext=.md"}, "A clean line.\n"},
		{"ls-config", []string{"--config=" + ini, "ls-config"}, ""},
		{"help", []string{"--help"}, ""},
		{"version", []string{"--version"}, ""},
		{"missing file", []string{"--config=" + ini, filepath.Join(dir, "no-such-file.md")}, ""},
	}
	for _, c := range cases {
		want := runVale(c.args, c.stdin)
		got := runVCS(append([]string{"vale"}, c.args...), c.stdin)
		if got != want {
			t.Errorf("%s: vcs vale differs from vale\n got  %+v\n want %+v", c.name, got, want)
		}
	}
}

// A finding proves the check ran, so the test does not pass on two empty results.
func TestValeFindsSomething(t *testing.T) {
	dir := writeValeProject(t)
	r := runVCS([]string{"vale", "--config=" + filepath.Join(dir, ".vale.ini"), filepath.Join(dir, "doc.md")}, "")
	if r.code == 0 || !strings.Contains(r.out+r.errOut, "foobar") {
		t.Fatalf("vale found nothing: %+v", r)
	}
}
