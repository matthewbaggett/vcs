package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	valecli "github.com/matthewbaggett/vale/v3/cli"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/lint"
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

func TestValeConfigArg(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }
	for _, tc := range []struct {
		args []string
		env  string
		want string
	}{
		{[]string{"comment", "add", "5", "--body", "x"}, "", ""},
		{[]string{"comment", "add", "5", "--vale-config", "/r/b/.vale.ini", "--body", "x"}, "", "/r/b/.vale.ini"},
		{[]string{"comment", "add", "5", "--vale-config=/r/b/.vale.ini"}, "", "/r/b/.vale.ini"},
		{[]string{"comment", "add", "5"}, "/env/.vale.ini", "/env/.vale.ini"},
		{[]string{"comment", "add", "5", "--vale-config=/flag.ini"}, "/env/.vale.ini", "/flag.ini"},
		{[]string{"vale", "--config", "x.ini", "--vale-config", "y.ini"}, "", ""},
		{[]string{"lexi", "--vale-config=y.ini"}, "", ""},
		{[]string{"alex", "--stdin"}, "/env/.vale.ini", "/env/.vale.ini"},
	} {
		if got := ValeConfigArg(tc.args, env(tc.env)); got != tc.want {
			t.Errorf("%v env=%q: got %q, want %q", tc.args, tc.env, got, tc.want)
		}
	}
}

func TestValeConfigFlagIsAKnownFlag(t *testing.T) {
	var body string
	code, _, errOut := run(t, fake{comment: &body}, nil, true, "comment", "add", "5", "--body", "Plain.", "--vale-config", "/r/b/.vale.ini")
	if code != ExitOK || strings.Contains(errOut, "unknown flag") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestAdvisoryFindingsDontStopTheSend(t *testing.T) {
	var body string
	c := fake{comment: &body}
	findings := []lint.Finding{
		{Checker: "vale", Line: 1, Column: 3, Rule: "Microsoft.Contractions", Message: "Use 'doesn't'."},
	}
	env := func(advisory func(lint.Finding) bool, fs []lint.Finding) (Env, *bytes.Buffer) {
		var out, errb bytes.Buffer
		return Env{
			Stdout: &out, Stderr: &errb,
			Getenv:    func(string) string { return "" },
			RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
			NewClient: func(string, string) (forge.Client, error) { return c, nil },
			Checkers:  []lint.Checker{stubChecker{fs: fs}},
			Advisory:  advisory,
		}, &errb
	}
	microsoft := func(f lint.Finding) bool { return strings.HasPrefix(f.Rule, "Microsoft.") }

	// An advisory finding prints and the text goes out.
	e, errb := env(microsoft, findings)
	if code := Run(context.Background(), []string{"comment", "add", "5", "--body", "It does not."}, e); code != ExitOK || body != "It does not." {
		t.Fatalf("advisory: code=%d body=%q err=%q", code, body, errb.String())
	}
	if !strings.Contains(errb.String(), "advisory: stub") && !strings.Contains(errb.String(), "advisory: vale") {
		t.Errorf("the finding is not printed as advisory: %q", errb.String())
	}
	if !strings.Contains(errb.String(), "1 advisory finding(s)") {
		t.Errorf("no advisory count: %q", errb.String())
	}

	// With no advisory function, the same finding stops the send.
	body = ""
	e, errb = env(nil, findings)
	if code := Run(context.Background(), []string{"comment", "add", "5", "--body", "It does not."}, e); code != ExitLint || body != "" {
		t.Fatalf("no advisory: code=%d body=%q err=%q", code, body, errb.String())
	}

	// One stop among advisory findings still stops. The count is of stops only.
	mixed := append([]lint.Finding{{Checker: "vale", Line: 2, Column: 1, Rule: "ASD.Words", Message: "bad"}}, findings...)
	e, errb = env(microsoft, mixed)
	if code := Run(context.Background(), []string{"comment", "add", "5", "--body", "It does not."}, e); code != ExitLint || body != "" {
		t.Fatalf("mixed: code=%d body=%q", code, body)
	}
	if !strings.Contains(errb.String(), "1 finding(s). Nothing was sent") {
		t.Errorf("mixed output: %q", errb.String())
	}
}
