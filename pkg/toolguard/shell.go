package toolguard

import (
	"regexp"
	"slices"
	"strings"
)

// This file reads a shell command as the scripts did: not a full shell, only enough to find the
// command word of each simple command.

var (
	tokRe   = regexp.MustCompile(`(?:"(?:[^"\\]|\\.)*"|'[^']*'|\\.|[^\s"'\\])+`)
	substRe = regexp.MustCompile(`\$\(([^()]*)\)`)
	tickRe  = regexp.MustCompile("`([^`]*)`")
	heredoc = regexp.MustCompile(`^<<-?\s*(?:"([A-Za-z_]\w*)"|'([A-Za-z_]\w*)'|([A-Za-z_]\w*))`)

	shellRe  = regexp.MustCompile(`^(sh|bash|zsh|dash|ksh|eval)$`)
	prefixes = []string{"sudo", "env", "command", "exec", "time", "nohup", "xargs", "builtin", "nice", "do", "then", "else", "elif", "if", "while", "until", "!", "{"}
	// chainPrefixes are the words that the commit chain check skips.
	chainPrefixes = []string{"sudo", "env", "command", "exec", "time", "nohup", "builtin", "nice"}
)

// segments splits a command into simple commands. It splits at each shell mark without quotes.
func segments(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	esc := false
	for _, c := range s {
		switch {
		case esc:
			esc = false
		case c == '\\' && quote != '\'':
			esc = true
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case strings.ContainsRune(";&|()`\n", c):
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteRune(c)
	}
	return append(out, cur.String())
}

// bare drops a leading backslash and each quote of a word.
func bare(t string) string {
	return strings.NewReplacer(`"`, "", `'`, "").Replace(strings.TrimPrefix(t, `\`))
}

// words returns the words of a simple command, as written and bare.
func words(seg string) (raw, t []string) {
	raw = tokRe.FindAllString(seg, -1)
	for _, w := range raw {
		t = append(t, bare(w))
	}
	return raw, t
}

// commandWord is the index of the first word that names a command, or len(t).
func commandWord(t []string) int {
	i := 0
	for i < len(t) && (slices.Contains(prefixes, t[i]) || strings.HasPrefix(t[i], "-") || strings.Contains(t[i], "=") || t[i] == "{}") {
		i++
	}
	return i
}

func base(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// unquote drops one pair of quotes around a whole word.
func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// inner lists the text of each $(...) and backtick pair of a segment.
func inner(seg string) []string {
	var out []string
	for _, re := range []*regexp.Regexp{substRe, tickRe} {
		for _, m := range re.FindAllStringSubmatch(seg, -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// heredocTag is the end word of a heredoc that starts on this line, or empty.
func heredocTag(line string) string {
	for i := 0; i+1 < len(line); i++ {
		if line[i:i+2] != "<<" || (i > 0 && line[i-1] == '<') || (i+2 < len(line) && line[i+2] == '<') {
			continue
		}
		if m := heredoc.FindStringSubmatch(line[i:]); m != nil {
			return m[1] + m[2] + m[3]
		}
	}
	return ""
}

// dropHeredocs removes each heredoc body. A body is text, not commands.
func dropHeredocs(s string) string {
	var keep []string
	tag := ""
	for _, line := range strings.Split(s, "\n") {
		if tag != "" {
			if strings.TrimSpace(line) == tag {
				tag = ""
			}
			continue
		}
		keep = append(keep, line)
		tag = heredocTag(line)
	}
	return strings.Join(keep, "\n")
}
