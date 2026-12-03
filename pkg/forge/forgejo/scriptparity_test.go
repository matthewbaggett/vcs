package forgejo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// vcs-board.sh decoded five entities, turned a tab, a CR, and an LF into one space, and stripped
// terminal colors and the bidi marks. It kept each run of spaces.
func TestBoardTextMatchesTheScript(t *testing.T) {
	for in, want := range map[string]string{
		"Fix &amp; &lt;go&gt; &quot;now&quot; &#39;x&#39;": `Fix & <go> "now" 'x'`,
		"a\tb\r\nc":                 "a b  c",
		"A  B":                      "A  B",
		"\x1b[31mred\x1b[0m":        "red",
		"\u2068bidi\u2069 text":     "bidi text",
		"&amp;lt; stays one decode": "&lt; stays one decode",
		"&copy; is not in the five": "&copy; is not in the five",
		"  edges are kept  ":        "  edges are kept  ",
	} {
		if got := text(in); got != want {
			t.Errorf("text(%q) = %q, want %q", in, got, want)
		}
	}
}

// With no token and no login, an attach stops before any request and reports an unavailable
// call, as vcs-attach.sh did with exit 69.
func TestAttachWithNoTokenSendsNothing(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	f := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(Config{BaseURL: srv.URL, Repo: "o/r"})
	_, err := c.Attach(context.Background(), 5, []string{f})
	if !errors.Is(err, forge.ErrUnsupported) || calls != 0 {
		t.Errorf("err %v, %d request(s), want ErrUnsupported and none", err, calls)
	}
}
