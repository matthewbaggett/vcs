// Package doctor checks that a project forces its agents to use vcs. It reads the Claude Code
// settings and the git hook wiring, and it reports what to change. It never edits a file and
// never calls the network.
package doctor

import (
	"fmt"
	"strings"
)

// Status is the outcome of one check.
type Status string

// The three outcomes. A warning never fails the run.
const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fix  Status = "fix"
)

// Result is one line of the report.
type Result struct {
	Name    string `json:"name"`
	Status  Status `json:"status"`
	Message string `json:"message"`
}

// Report holds every result, in the order of the checks.
type Report struct {
	Results []Result `json:"checks"`
}

// Count returns how many results have a status.
func (r Report) Count(s Status) int {
	n := 0
	for _, x := range r.Results {
		if x.Status == s {
			n++
		}
	}
	return n
}

// Failed tells whether any check needs a fix.
func (r Report) Failed() bool { return r.Count(Fix) > 0 }

// Fixes returns only the results that need a fix.
func (r Report) Fixes() []Result {
	var out []Result
	for _, x := range r.Results {
		if x.Status == Fix {
			out = append(out, x)
		}
	}
	return out
}

// Line formats one result as `[ok]`, `[warn]`, or `[FIX]`, then the check name and the message.
func (x Result) Line() string {
	tag := "[ok]  "
	switch x.Status {
	case Fix:
		tag = "[FIX] "
	case Warn:
		tag = "[warn] "
	}
	return fmt.Sprintf("  %s%s: %s", tag, x.Name, x.Message)
}

// Text formats the whole report: one header, then one line for each check.
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "VCS DOCTOR: %d ok, %d to fix", r.Count(OK), r.Count(Fix))
	if w := r.Count(Warn); w > 0 {
		fmt.Fprintf(&b, ", %d warning", w)
		if w > 1 {
			b.WriteString("s")
		}
	}
	b.WriteString(".\n")
	for _, x := range r.Results {
		b.WriteString(x.Line() + "\n")
	}
	return b.String()
}

// Options says what to check and where to read.
type Options struct {
	// Root is the project root.
	Root string
	// Home is the home directory of the user. An empty value skips the user settings.
	Home string
	// Version is the version of this binary. The mise.toml pin is compared with it.
	Version string
	// Git runs git in Root and returns its output. A nil value makes the git checks fail.
	Git func(args ...string) (string, error)
	// SkipInstalled skips the check for installed git hooks. A CI checkout has none.
	SkipInstalled bool
}

// Run runs every check.
func Run(o Options) Report {
	r := SettingsReport(o)
	r.Results = append(r.Results, ProjectReport(o).Results...)
	return r
}

// SettingsReport runs the checks of the Claude Code settings: the deny list, the guard hook, the
// bypasses, `permissions.allow`, and the rules that cover a merge. `vcs git commit` runs these.
func SettingsReport(o Options) Report {
	s, problems := loadSettings(o)
	var r Report
	r.Results = append(r.Results, problems...)
	r.Results = append(r.Results, checkDeny(s)...)
	r.Results = append(r.Results, checkGuardHook(o, s)...)
	r.Results = append(r.Results, checkBypass(s)...)
	r.Results = append(r.Results, checkAllow(s)...)
	r.Results = append(r.Results, checkMerge(s)...)
	return r
}

// ProjectReport runs the checks of mise.toml, hk.pkl, and the git hooks.
func ProjectReport(o Options) Report {
	var r Report
	r.Results = append(r.Results, checkMise(o))
	r.Results = append(r.Results, checkHk(o)...)
	r.Results = append(r.Results, checkGitHooks(o)...)
	return r
}

func ok(name, format string, a ...any) Result {
	return Result{Name: name, Status: OK, Message: fmt.Sprintf(format, a...)}
}

func fix(name, format string, a ...any) Result {
	return Result{Name: name, Status: Fix, Message: fmt.Sprintf(format, a...)}
}

func warn(name, format string, a ...any) Result {
	return Result{Name: name, Status: Warn, Message: fmt.Sprintf(format, a...)}
}
