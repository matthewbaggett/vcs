package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const biased = "His network looks good.\n"

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, dir, text string) int {
	t.Helper()
	checkers, _, err := Setup(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	found, err := Run(text, checkers...)
	if err != nil {
		t.Fatal(err)
	}
	return len(found)
}

// A rule or a word that the project excepts gives no finding, and the rest still does.
func TestAllowStopsAFinding(t *testing.T) {
	for _, entry := range []string{"her-him", "His", "HIS"} {
		dir := t.TempDir()
		if n := count(t, dir, biased); n != 1 {
			t.Fatalf("before: %d findings", n)
		}
		added, err := Allow(filepath.Join(dir, AllowName), entry)
		if err != nil || !added {
			t.Fatalf("%s: added %v, %v", entry, added, err)
		}
		if n := count(t, dir, biased); n != 0 {
			t.Errorf("%s: %d findings after the exception", entry, n)
		}
	}
}

func TestAllowKeepsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), AllowName)
	write(t, path, "# Ours.\n[checks]\ngofmt = \"warn\"\n")
	for _, entry := range []string{"one", "two", `a "quoted" word`} {
		if _, err := Allow(path, entry); err != nil {
			t.Fatal(err)
		}
	}
	if added, err := Allow(path, "One"); err != nil || added {
		t.Errorf("a second time: %v %v", added, err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(raw), "# Ours.\n[checks]\ngofmt = \"warn\"\n\n[lint.allow]\n") {
		t.Errorf("file changed:\n%s", raw)
	}
	if got, err := parseAllow(path, string(raw)); err != nil || len(got) != 3 {
		t.Errorf("entries %v %v", got, err)
	}
}

func TestAllowRefuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), AllowName)
	for _, entry := range []string{"", "  ", "two\nlines"} {
		if _, err := Allow(path, entry); err == nil {
			t.Errorf("%q was accepted", entry)
		}
	}
	write(t, path, "lint = { allow = { a = true } }\n")
	if _, err := Allow(path, "b"); err == nil {
		t.Error("an inline table was changed")
	}
	write(t, path, "not toml [")
	if _, err := Allow(path, "b"); err == nil {
		t.Error("a broken file was changed")
	}
	if _, _, err := Setup(filepath.Dir(path), ""); err == nil {
		t.Error("a broken file passed Setup")
	}
}

// The search for exceptions stops at the top of the work tree.
func TestAllowStopsAtTheWorkTree(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, AllowName), "[lint.allow]\noutside = true\n")
	write(t, filepath.Join(root, "repo", ".git", "HEAD"), "x")
	write(t, filepath.Join(root, "repo", AllowName), "[lint.allow]\ninside = true\n")
	write(t, filepath.Join(root, "repo", "sub", AllowName), "[lint.allow]\ndeeper = true\n")
	got, err := loadAllow(filepath.Join(root, "repo", "sub"))
	if err != nil || strings.Join(got, ",") != "deeper,inside" {
		t.Errorf("%v %v", got, err)
	}
}

func valeRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".vale.ini"), "StylesPath = styles\n[*.md]\nBasedOnStyles = Test\nTest.Off = NO\n")
	write(t, filepath.Join(dir, "styles", "Test", "Foo.yml"), "extends: existence\nmessage: \"Avoid '%s'.\"\nlink: https://example.test/foo\nlevel: error\ntokens:\n  - foobar\n")
	write(t, filepath.Join(dir, "styles", "Test", "Off.yml"), "extends: existence\nmessage: off\ntokens:\n  - zzz\n")
	return dir
}

func TestAllowAppliesToVale(t *testing.T) {
	for _, entry := range []string{"Test.Foo", "foobar"} {
		dir := valeRepo(t)
		if n := count(t, dir, "A foobar here.\n"); n != 1 {
			t.Fatalf("before: %d", n)
		}
		if _, err := Allow(filepath.Join(dir, AllowName), entry); err != nil {
			t.Fatal(err)
		}
		if n := count(t, dir, "A foobar here.\n"); n != 0 {
			t.Errorf("%s: %d findings", entry, n)
		}
	}
}

func TestDescribe(t *testing.T) {
	dir := valeRepo(t)
	write(t, filepath.Join(dir, ".alexrc"), "{}")
	write(t, filepath.Join(dir, ".vcs.yml"), "lint:\n  advisory: [lexi]\n")
	write(t, filepath.Join(dir, AllowName), "[lint.allow]\nfoobar = true\n")
	rules, err := Describe(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Rule{}
	for _, r := range rules {
		got[r.Name] = r
	}
	if r := got["Test.Foo"]; r.Level != "error" || r.File != filepath.Join(dir, ".vale.ini") {
		t.Errorf("vale rule: %+v", r)
	}
	if _, ok := got["Test.Off"]; ok {
		t.Error("a rule that is off is listed")
	}
	if r := got["retext-equality"]; r.Level != "advisory" || r.File != filepath.Join(dir, ".alexrc") {
		t.Errorf("lexi list: %+v", r)
	}
	if r := got["foobar"]; r.Level != "allowed" || r.Checker != "allow" {
		t.Errorf("exception: %+v", r)
	}
}

func TestExplain(t *testing.T) {
	dir := valeRepo(t)
	e, err := Explain(dir, "", "test.foo")
	if err != nil || e == nil || e.Rule != "Test.Foo" || e.Message != "Avoid '<text>'." || e.Link == "" || e.File == "" {
		t.Errorf("vale: %+v %v", e, err)
	}
	e, err = Explain(dir, "", "her-him")
	if err != nil || e == nil || e.Checker != "lexi" || !strings.Contains(e.Message, "insensitive") {
		t.Errorf("lexi: %+v %v", e, err)
	}
	for _, rule := range []string{"Test.Nothing", "no-such-rule"} {
		if e, err := Explain(dir, "", rule); err != nil || e != nil {
			t.Errorf("%s: %+v %v", rule, e, err)
		}
	}
}

func TestMarkdownSection(t *testing.T) {
	for glob, want := range map[string]bool{"*": true, "*.md": true, "docs/*.md": true, "*.{md,txt}": true, "*.{go,py}": false, "*.txt": false} {
		if markdownSection(glob) != want {
			t.Errorf("%s: want %v", glob, want)
		}
	}
}
