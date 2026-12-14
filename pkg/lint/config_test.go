package lint

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigFindsAParent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ConfigName), "lint:\n  advisory: [Microsoft, lexi]\n  ignore: ['[A-Z]+-[0-9]+']\n")
	c, err := LoadConfig(filepath.Join(root, "a", "b"))
	if err != nil || len(c.Advisory) != 2 || len(c.IgnoreExprs()) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestLoadConfigNoFile(t *testing.T) {
	c, err := LoadConfig(t.TempDir())
	if err != nil || len(c.Advisory) != 0 || c.IsAdvisory(Finding{Checker: "vale", Rule: "Microsoft.Contractions"}) {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestLoadConfigBadPattern(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ConfigName), "lint:\n  ignore: ['[A-']\n")
	if _, err := LoadConfig(root); err == nil || !strings.Contains(err.Error(), "lint.ignore") {
		t.Fatalf("want a pattern error, got %v", err)
	}
	writeFile(t, filepath.Join(root, ConfigName), "lint: [not, a, map\n")
	if _, err := LoadConfig(root); err == nil {
		t.Fatal("want a parse error")
	}
}

func TestIsAdvisory(t *testing.T) {
	c := &Config{Advisory: []string{"Microsoft", "Vale.Spelling", "lexi"}}
	for _, tc := range []struct {
		f    Finding
		want bool
	}{
		{Finding{Checker: "vale", Rule: "Microsoft.Contractions"}, true},
		{Finding{Checker: "vale", Rule: "microsoft.Acronyms"}, true},
		{Finding{Checker: "vale", Rule: "Vale.Spelling"}, true},
		{Finding{Checker: "vale", Rule: "Vale.Terms"}, false},
		{Finding{Checker: "vale", Rule: "ASD.Words"}, false},
		{Finding{Checker: "lexi", Rule: "failed"}, true},
	} {
		if got := c.IsAdvisory(tc.f); got != tc.want {
			t.Errorf("%+v: got %v", tc.f, got)
		}
	}
	var none *Config
	if none.IsAdvisory(Finding{Checker: "lexi"}) {
		t.Error("a nil config has no advisory entry")
	}
}

func TestMarkIgnoredWrapsAndMapsColumns(t *testing.T) {
	re := []*regexp.Regexp{regexp.MustCompile(`[A-Z]+-[0-9]+`)}
	got, back := markIgnored("Fix APP-1640 and CMS-7 now.\nPlain line.", re)
	if got != "Fix `APP-1640` and `CMS-7` now.\nPlain line." {
		t.Fatalf("got %q", got)
	}
	// "now" sits at column 24 of the original, and at column 28 of the marked text.
	if c := back(1, 28); c != 24 {
		t.Errorf("column 28 maps to %d, want 24", c)
	}
	if c := back(1, 1); c != 1 {
		t.Errorf("column 1 maps to %d", c)
	}
	if c := back(2, 3); c != 3 {
		t.Errorf("line 2 maps to %d", c)
	}
	same, id := markIgnored("No pattern here", nil)
	if same != "No pattern here" || id(1, 5) != 5 {
		t.Error("with no pattern the text stays as it was")
	}
}

func TestMergeSpans(t *testing.T) {
	got := mergeSpans([][2]int{{5, 9}, {0, 3}, {2, 4}, {9, 12}})
	want := [][2]int{{0, 4}, {5, 12}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// valeIni writes a small Vale setup: one style with a rule that flags the word "utilize", and a
// rule that flags any word of capitals, which is how an issue key looks to Microsoft.Acronyms.
func valeIni(t *testing.T, dir string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "styles", "Test", "Util.yml"), "extends: existence\nmessage: \"Use 'use' for '%s'.\"\nlevel: error\nignorecase: true\ntokens:\n  - utilize\n")
	writeFile(t, filepath.Join(dir, "styles", "Test", "Caps.yml"), "extends: existence\nmessage: \"'%s' is an unknown acronym.\"\nlevel: error\nscope: text\nnonword: true\ntokens:\n  - '\\b[A-Z]{2,}\\b'\n")
	writeFile(t, filepath.Join(dir, ".vale.ini"), "StylesPath = styles\nMinAlertLevel = suggestion\n\n[*.md]\nBasedOnStyles = Test\n")
}

func TestSetupIgnoreAndAdvisory(t *testing.T) {
	dir := t.TempDir()
	valeIni(t, dir)
	text := "We utilize APP-1640 for the CMS tool here and it is good.\n"

	// Without a config, the issue key and the word both fire.
	cs, _, err := Setup(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	fs, err := Run(text, cs...)
	if err != nil {
		t.Fatal(err)
	}
	var caps, util int
	for _, f := range fs {
		switch f.Rule {
		case "Test.Caps":
			caps++
		case "Test.Util":
			util++
		}
	}
	if caps != 2 || util != 1 || len(cs) != 2 {
		t.Fatalf("plain run: caps=%d util=%d findings=%v", caps, util, fs)
	}

	// With an ignore pattern, the key is skipped. CMS stays, and the column of Util is the same.
	writeFile(t, filepath.Join(dir, ConfigName), "lint:\n  advisory: [Test.Caps]\n  ignore: ['[A-Z]+-[0-9]+']\n")
	cs, cfg, err := Setup(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	fs, err = Run(text, cs...)
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	for _, f := range fs {
		rules = append(rules, f.Rule)
		if f.Rule == "Test.Util" && f.Column != 4 {
			t.Errorf("Util column %d, want 4", f.Column)
		}
		if f.Rule == "Test.Caps" && f.Column != 29 {
			t.Errorf("CMS column %d, want 29", f.Column)
		}
		if f.Rule == "Test.Caps" && !cfg.IsAdvisory(f) {
			t.Error("Test.Caps should be advisory")
		}
	}
	if strings.Join(rules, ",") != "Test.Util,Test.Caps" {
		t.Fatalf("rules %v", rules)
	}
}

func TestSetupValeConfigFlag(t *testing.T) {
	other := t.TempDir()
	valeIni(t, other)
	writeFile(t, filepath.Join(other, ConfigName), "lint:\n  advisory: [lexi]\n")
	here := t.TempDir() // holds no .vale.ini
	cs, _, err := Setup(here, "")
	if err != nil || len(cs) != 1 {
		t.Fatalf("no config: %d checkers, %v", len(cs), err)
	}
	cs, cfg, err := Setup(here, filepath.Join(other, ".vale.ini"))
	if err != nil || len(cs) != 2 || !cfg.IsAdvisory(Finding{Checker: "lexi"}) {
		t.Fatalf("with the flag: %d checkers, %+v, %v", len(cs), cfg, err)
	}
	if _, _, err := Setup(here, filepath.Join(other, "missing.ini")); err == nil {
		t.Error("a missing Vale config is an error")
	}
	if _, _, err := Setup(here, other); err == nil {
		t.Error("a folder is not a Vale config")
	}
}

func TestSetupLexiAllowList(t *testing.T) {
	dir := t.TempDir()
	cs, _, err := Setup(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if fs, _ := Run("3 checks failed", cs...); len(fs) != 1 || fs[0].Rule != "failed" {
		t.Fatalf("without an allow list: %v", fs)
	}
	writeFile(t, filepath.Join(dir, ".alexrc.json"), `{"allow":["failed"]}`)
	cs, _, err = Setup(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if fs, _ := Run("3 checks failed", cs...); len(fs) != 0 {
		t.Fatalf("with the allow list: %v", fs)
	}
}
