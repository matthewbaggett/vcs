package lint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/matthewbaggett/vale/v3/pkg/vale"
)

// scriptCheck runs one Vale script rule of a checkout, as a commit and the guard load it.
func scriptCheck(t *testing.T, script string) ([]Finding, error) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".vale.ini", "StylesPath = styles\nMinAlertLevel = suggestion\n[*.md]\nBasedOnStyles = S\n")
	write("styles/S/Rule.yml", "extends: script\nmessage: found\nlevel: error\nscope: raw\nscript: |\n"+script)
	// A module beside the rule, which an import must not reach.
	write("styles/config/scripts/other.tengo", "x := 1\n")
	write("other.tengo", "x := 1\n")
	t.Chdir(dir)
	v, err := NewVale(vale.Options{ConfigPath: filepath.Join(dir, ".vale.ini")})
	if err != nil {
		return nil, err
	}
	return v.CheckAs(filepath.Join(dir, "text.md"), "Some text.\n")
}

// A .vale.ini of a checkout that the user did not choose can hold a script rule. A script must
// not reach files or programs.
func TestAValeScriptCannotReachTheSystem(t *testing.T) {
	const match = "  matches := [{begin: 0, end: 4}]\n"
	// The control: a plain script runs and finds something, so the rule is in use.
	if found, err := scriptCheck(t, match); err != nil || len(found) != 1 {
		t.Fatalf("the plain script: %v %v", found, err)
	}
	for _, module := range []string{"os", "./other", "other"} {
		found, err := scriptCheck(t, "  m := import(\""+module+"\")\n"+match)
		if err == nil {
			t.Errorf("import(%q) ran: %v", module, found)
		}
	}
}
