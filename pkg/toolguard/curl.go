package toolguard

import (
	"regexp"
	"strings"
)

var (
	curlBaseRe  = regexp.MustCompile(`^curl(\.exe)?$`)
	writeRe     = regexp.MustCompile(`(?i)^(POST|PUT|PATCH|DELETE)$`)
	requestEqRe = regexp.MustCompile(`^(?:--request=|-[a-zA-Z]*X)(.+)$`)
	requestRe   = regexp.MustCompile(`^(?:--request|-[a-zA-Z]*X)$`)
	getRe       = regexp.MustCompile(`^(?:--get$|-[a-zA-Z]*G)`)
	dataRe      = regexp.MustCompile(`^(?:--data(?:-[a-z]+)*(?:=|$)|-[a-zA-Z]*d)`)
	formRe      = regexp.MustCompile(`^(?:--(?:form(?:-string)?|upload-file|json)(?:=|$)|-[a-zA-Z]*[FT])`)
	forgeHostRe = regexp.MustCompile(`(?i)git\.grey\.ooo`)
)

// curlWrite returns the first simple command that writes to git.grey.ooo with curl, or empty.
func curlWrite(all, s string) string {
	for _, seg := range segments(s) {
		for _, in := range inner(seg) {
			if r := curlWrite(all, in); r != "" {
				return r
			}
		}
		raw, t := words(seg)
		i := commandWord(t)
		if i >= len(t) {
			continue
		}
		b := base(t[i])
		if shellRe.MatchString(b) {
			for _, r := range raw[i+1:] {
				if got := curlWrite(all, unquote(r)); got != "" {
					return got
				}
			}
			continue
		}
		if !curlBaseRe.MatchString(b) || !curlWrites(t[i+1:]) {
			continue
		}
		if !forgeHostRe.MatchString(seg) && (!strings.Contains(seg, "$") || !forgeHostRe.MatchString(all)) {
			continue
		}
		return seg
	}
	return ""
}

// curlWrites reports whether the words of a curl call send a write.
func curlWrites(args []string) bool {
	write, data, get := false, false, false
	for k, a := range args {
		next := ""
		if k+1 < len(args) {
			next = args[k+1]
		}
		switch m := requestEqRe.FindStringSubmatch(a); {
		case m != nil:
			write = write || writeRe.MatchString(m[1])
		case requestRe.MatchString(a):
			write = write || writeRe.MatchString(next)
		case getRe.MatchString(a):
			get = true
		case dataRe.MatchString(a):
			data = true
		case formRe.MatchString(a):
			write = true
		}
	}
	return write || (data && !get)
}

// curlUse names the vcs command for the address that a curl write goes to.
func curlUse(seg string) string {
	for _, c := range []struct{ part, use string }{
		{"/comments", "vcs comment add|edit|delete"},
		{"/actions/secrets", "vcs secret set|delete"},
		{"/api/packages/", "vcs package upload (it scopes the owner, the type, and the file name, and lists old versions)"},
		{"/labels", "vcs label create|rename"},
		{"/milestones", "vcs milestone create"},
		{"/times", "vcs time add"},
		{"/pulls", "vcs pr create|edit|merge|close"},
		{"/issues", "vcs issue create|edit"},
	} {
		if strings.Contains(seg, c.part) {
			return c.use
		}
	}
	return "the matching vcs command (vcs issue, vcs pr, vcs comment, vcs label, vcs milestone, or vcs time)"
}
