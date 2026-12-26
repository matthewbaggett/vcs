package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `vcs vale sync` asks for a grammar with no VALE_GRAMMARS_URL set, and a set one wins.
func TestValeSyncFindsGrammars(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		asked = append(asked, req.URL.Path)
		http.NotFound(w, req)
	}))
	defer srv.Close()
	old := grammarsURL
	grammarsURL = srv.URL + "/default"
	defer func() { grammarsURL = old }()

	dir := t.TempDir()
	ini := filepath.Join(dir, ".vale.ini")
	if err := os.WriteFile(ini, []byte("StylesPath = styles\nGrammars = go\n\n[*.go]\nBasedOnStyles = Vale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ set, want string }{{"", "/default/grammar-go.zip"}, {srv.URL + "/mine", "/mine/grammar-go.zip"}} {
		asked = nil
		t.Setenv(grammarsURLVar, c.set)
		var out, errb bytes.Buffer
		valeMain([]string{"--config=" + ini, "sync"}, Env{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb})
		if len(asked) == 0 || asked[0] != c.want {
			t.Errorf("set %q: asked %v, want %s\n%s%s", c.set, asked, c.want, out.String(), errb.String())
		}
		if got := os.Getenv(grammarsURLVar); got != c.set {
			t.Errorf("the variable is left as %q, want %q", got, c.set)
		}
	}
}
