package doctor

import (
	"regexp"
	"strings"
)

// This file reads just enough of Pkl to find the steps of each hk hook. It does not run Pkl. It
// drops the comments, then reads the braces. A step that sits in a comment does not count.

// stripComments removes // and /* */ comments. A comment marker inside a string stays.
func stripComments(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '"':
			j := skipString(src, i)
			b.WriteString(src[i:j])
			i = j - 1
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			i += end + 3
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// skipString returns the index after the string that starts at i.
func skipString(s string, i int) int {
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		}
	}
	return len(s)
}

// block returns the text inside the braces that open at s[open], and the index after the close.
func block(s string, open int) (string, int) {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '"':
			i = skipString(s, i) - 1
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[open+1 : i], i + 1
			}
		}
	}
	return s[open+1:], len(s)
}

type entry struct{ name, body string }

var (
	entryRe = regexp.MustCompile(`\["([^"]+)"\]`)
	// openRe matches what may sit between the name and the brace: `{`, or `= new Step {`.
	openRe = regexp.MustCompile(`^\s*(?:=\s*new\s+\w+\s*)?\{`)
)

// entries lists the `["name"] { body }` members at the top level of a body.
func entries(body string) []entry {
	var out []entry
	depth := 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '"':
			i = skipString(body, i) - 1
		case '{':
			depth++
		case '}':
			depth--
		case '[':
			if depth != 0 {
				continue
			}
			m := entryRe.FindStringSubmatchIndex(body[i:])
			if m == nil || m[0] != 0 {
				continue
			}
			name := body[i+m[2] : i+m[3]]
			j := i + m[1]
			open := openRe.FindStringIndex(body[j:])
			if open == nil {
				continue
			}
			inner, end := block(body, j+open[1]-1)
			out = append(out, entry{name, inner})
			i = end - 1
		}
	}
	return out
}

var (
	localRe   = regexp.MustCompile(`local\s+(\w+)\s*=\s*new\s+[^{=]*\{`)
	hooksRe   = regexp.MustCompile(`(?m)^\s*hooks\s*\{`)
	stepsRef  = regexp.MustCompile(`steps\s*=\s*(\w+)\s*(?:\n|$|\})`)
	stepsBody = regexp.MustCompile(`steps\s*(?:=\s*new[^{=]*)?\{`)
	commandRe = regexp.MustCompile(`\b(?:check|fix|run)\s*=\s*"`)
)

// parseHk returns the steps of each hook of an hk.pkl file, by hook name.
func parseHk(src string) map[string][]hkStep {
	src = stripComments(src)
	locals := map[string]string{}
	for _, m := range localRe.FindAllStringSubmatchIndex(src, -1) {
		body, _ := block(src, m[1]-1)
		locals[src[m[2]:m[3]]] = body
	}
	out := map[string][]hkStep{}
	for _, h := range hooksRe.FindAllStringIndex(src, -1) {
		body, _ := block(src, h[1]-1)
		for _, hook := range entries(body) {
			out[hook.name] = append(out[hook.name], stepsOf(hook.body, locals)...)
		}
	}
	return out
}

// stepsOf reads the steps of one hook body. The steps are inline, or they name a local mapping.
func stepsOf(body string, locals map[string]string) []hkStep {
	var list string
	if m := stepsRef.FindStringSubmatch(body); m != nil {
		list = locals[m[1]]
	} else if m := stepsBody.FindStringIndex(body); m != nil {
		list, _ = block(body, m[1]-1)
	}
	var out []hkStep
	for _, e := range entries(list) {
		s := hkStep{name: e.name}
		if commandRe.MatchString(e.body) {
			s.command = commandText(e.body)
		}
		out = append(out, s)
	}
	return out
}

// commandText returns the text of the first check, fix, or run string of a step.
func commandText(body string) string {
	m := commandRe.FindStringIndex(body)
	if m == nil {
		return ""
	}
	end := skipString(body, m[1]-1)
	return body[m[1] : end-1]
}
