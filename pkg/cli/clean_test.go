package cli

import (
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestCleanTakesOutTerminalControl(t *testing.T) {
	for in, want := range map[string]string{
		"plain\ttext\nhere":                "plain\ttext\nhere",
		"a\x1b[2Jb\x1b[31mred\x1b[0m":      "abred",
		"t\x1b]0;title\x07x":               "tx",
		"t\x1b]8;;http://e\x1b\\link":      "tlink",
		"bell\x07 back\b del\x7f c1\u009b": "bell back del c1",
		"lone\x1b":                         "lone",
		"caf\u00e9 \u2713":                 "caf\u00e9 \u2713",
		"a\u202eb\u200dc":                  "ab\u200dc",
	} {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

// Each way that server text reaches the terminal takes the control characters out.
func TestServerTextIsCleaned(t *testing.T) {
	const evil = "x\x1b[2J\x07y"
	if got := field(evil); got != "xy" {
		t.Errorf("field: %q", got)
	}
	if got := commentLine(evil + "\nz"); got != `xy\nz` {
		t.Errorf("commentLine: %q", got)
	}
	code, out, _ := run(t, fake{log: "one " + evil + "\n", runs: []forge.Run{{ID: 9}}}, nil, true, "ci", "log", "7")
	if code != ExitOK || strings.ContainsAny(out, "\x1b\x07") {
		t.Errorf("ci log: %d %q", code, out)
	}
}
