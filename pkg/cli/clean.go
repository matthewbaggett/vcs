package cli

import (
	"regexp"
	"strings"
	"unicode"
)

// escapeRe matches a whole escape sequence: an operating system command with its end, a control
// sequence, or an escape with one more byte.
var escapeRe = regexp.MustCompile("\x1b(\\][^\x07\x1b]*(\x07|\x1b\\\\)?|\\[[0-?]*[ -/]*[@-~]|.)?")

// cleanText takes out what a server text could use to steer a terminal: escape sequences and control
// characters, such as a direction override. A new line, a tab, and the
// joiner of an emoji stay.
func cleanText(s string) string {
	s = escapeRe.ReplaceAllString(s, "")
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && r != '\u200d' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return -1
		}
		return r
	}, s)
}
