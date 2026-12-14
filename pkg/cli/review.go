package cli

import (
	"io"
	"os"
	"strconv"
	"strings"
)

// reviewEvents are the values of --event.
var reviewEvents = map[string]bool{"comment": true, "approve": true, "request-changes": true}

// reviewArgs checks the arguments of `vcs pr review`, reads the body file, and runs the prose
// lint on each text that will go out. It returns false, with the exit code, when the call must stop.
func reviewArgs(env Env, v Verb, o *opts) (int, bool) {
	if len(o.pos) != 1 {
		return usage(env, v), false
	}
	if n, err := strconv.Atoi(o.pos[0]); err != nil || n < 1 {
		return usage(env, v), false
	}
	if (o.flags["body"] == "") == (o.flags["body-file"] == "") {
		return usage(env, v), false
	}
	if ev, ok := o.flags["event"]; !ok {
		o.flags["event"] = "comment"
	} else if !reviewEvents[ev] {
		return usage(env, v), false
	}
	path, line, inline := o.flags["path"], o.flags["line"], o.flags["inline-body"]
	if (path == "") != (line == "") || (path == "") != (inline == "") {
		fprintln(env.Stderr, "vcs: --path, --line, and --inline-body go together")
		return ExitUsage, false
	}
	if line != "" {
		if n, err := strconv.Atoi(line); err != nil || n < 1 {
			return usage(env, v), false
		}
	}
	if f := o.flags["body-file"]; f != "" {
		var raw []byte
		var err error
		if f == "-" {
			raw, err = io.ReadAll(env.Stdin)
		} else {
			raw, err = os.ReadFile(f)
		}
		if err != nil || strings.TrimSpace(string(raw)) == "" {
			fprintf(env.Stderr, "vcs: cannot read a review text from %s\n", f)
			return ExitUsage, false
		}
		o.flags["body"] = string(raw)
	}
	for _, text := range []string{o.flags["body"], inline} {
		if text == "" {
			continue
		}
		if code := lintText(env, text); code != ExitOK {
			return code, false
		}
	}
	o.flags["body"] = stampTrace(env, o.flags, o.flags["body"])
	return ExitOK, true
}
