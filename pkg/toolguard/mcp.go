package toolguard

import (
	"regexp"
	"strings"
)

// The rules of hooks/mcp-write-guard.sh, for the tools of a Forgejo or Gitea MCP server.

var (
	forgeServerRe = regexp.MustCompile(`(?i)forgejo|gitea`)
	mcpVerbRe     = regexp.MustCompile(`(?i)(^|_)(create|edit|update|patch|add|delete|remove|set|close|merge|post|comment|label|assign|lock|start|stop)(_|$)`)
	mcpObjects    = []struct {
		name *regexp.Regexp
		use  string
	}{
		{regexp.MustCompile(`label`), "vcs label create|rename"},
		{regexp.MustCompile(`milestone`), "vcs milestone create"},
		{regexp.MustCompile(`comment`), "vcs comment add|edit|delete"},
		{regexp.MustCompile(`time|stopwatch`), "vcs time add"},
		{regexp.MustCompile(`pull|_pr_|_pr$|^pr_`), "vcs pr create|edit|ready|draft|merge|close"},
		{regexp.MustCompile(`issue`), "vcs issue create|edit"},
	}
)

// allStrings lists each string of a decoded JSON value.
func allStrings(v any, out []string) []string {
	switch x := v.(type) {
	case string:
		out = append(out, x)
	case []any:
		for _, e := range x {
			out = allStrings(e, out)
		}
	case map[string]any:
		for _, e := range x {
			out = allStrings(e, out)
		}
	}
	return out
}

// checkMCP returns why it refuses an MCP tool call, or empty.
func checkMCP(tool string, input map[string]any) string {
	server, name, ok := strings.Cut(strings.TrimPrefix(tool, "mcp__"), "__")
	if !ok || !forgeServerRe.MatchString(server) {
		return ""
	}
	if trailerRe.MatchString(strings.Join(allStrings(input, nil), "\n")) {
		return "This " + name + " call carries an AI-attribution line (Co-Authored-By: Claude, Generated with Claude Code, or similar). The user's rules forbid it, and they override the platform default. Remove it. VCS.md § Ground rules."
	}
	for _, o := range mcpObjects {
		if !o.name.MatchString(name) {
			continue
		}
		if mcpVerbRe.MatchString(name) {
			return "Write to the tracker with the vcs binary (" + o.use + "), not with the MCP tool " + name + ". The vcs command forces the ASD-STE100 lint on each text, and the MCP tool skips it. A read through the MCP server is fine. Forgejo-Scripts.md."
		}
		break
	}
	return ""
}
