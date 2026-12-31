package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/debuglog"
)

// Run runs one command line and returns the exit code. It also puts the command in the debug
// log.
func Run(ctx context.Context, args []string, env Env) int {
	args, on, err := debugFlag(args)
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
		return ExitUsage
	}
	if env.Debug == nil {
		return runLine(ctx, args, env)
	}
	words := expandAlias(args)
	o, _ := parse(feedbackFlagArgs(words))
	// A log of its own verbs would fill a log that a purge just removed.
	if len(o.pos) > 0 && o.pos[0] == "debug" {
		return runLine(ctx, args, env)
	}
	if name := o.flags["from-env"]; name != "" {
		env.Debug.Secret(env.Getenv(name))
	}
	if f := o.flags["value-file"]; f != "" && f != "-" {
		if raw, err := os.ReadFile(f); err == nil {
			env.Debug.Secret(string(raw))
		}
	}
	host, repo, _ := homeOf(env, o)
	branch := ""
	if env.Exec != nil && (on == nil || *on) {
		var out strings.Builder
		if env.Exec(ctx, "git", []string{"branch", "--show-current"}, &out, io.Discard) == 0 {
			branch = strings.TrimSpace(out.String())
		}
	}
	session := env.Getenv("VCS_SESSION")
	if session == "" {
		session = env.Getenv("CLAUDE_CODE_SESSION_ID") + env.Getenv("OPENCODE_SESSION_ID")
	}
	env.Debug.Start(on, session, repo, branch)
	defer env.Debug.Flush()
	start := time.Now()
	code := runLine(ctx, args, env)
	agent := "human"
	if env.IsAgent(o.caller) {
		agent = "agent"
	}
	env.Debug.Add(host, debuglog.Record{Kind: debuglog.Command, Args: args, Exit: &code, Millis: time.Since(start).Milliseconds(), Agent: agent})
	return code
}

// debugFlag takes --debug out of the arguments, wherever it stands, and gives its value. The
// verbs that pass their arguments to another program keep each one after their noun.
func debugFlag(args []string) ([]string, *bool, error) {
	var on *bool
	out := make([]string, 0, len(args))
	noun, takes := "", false
	for i, a := range args {
		if a == "--" || noun == "git" || noun == "lexi" || noun == "alex" || noun == "vale" {
			return append(out, args[i:]...), on, nil
		}
		name, value, has := strings.Cut(a, "=")
		switch {
		case takes: // the value of the flag before
			takes = false
		case name == "--debug":
			v := true
			if has {
				var err error
				if v, err = strconv.ParseBool(value); err != nil {
					return nil, nil, fmt.Errorf("--debug takes true or false, not %q", value)
				}
			}
			on = &v
			continue
		case strings.HasPrefix(a, "--"):
			takes = !has && valued[strings.TrimPrefix(a, "--")]
		case noun == "":
			noun = a
		}
		out = append(out, a)
	}
	return out, on, nil
}

// debugEvent puts one change that the forge showed in the debug log.
func (e Env) debugEvent(host string, event any) {
	if e.Debug == nil {
		return
	}
	raw, err := json.Marshal(event)
	if err != nil {
		return
	}
	e.Debug.Add(host, debuglog.Record{Kind: debuglog.Event, Text: string(raw)})
}

// logTime reads a moment: a time of RFC 3339, a date, or an age such as 24h.
func (e Env) logTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	now := time.Now
	if e.Now != nil {
		now = e.Now
	}
	if d, err := time.ParseDuration(s); err == nil && d >= 0 {
		return now().Add(-d), nil
	}
	if t, err := time.ParseInLocation(time.DateOnly, s, time.UTC); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return t, fmt.Errorf("%q is no date, time, or age", s)
	}
	return t, nil
}

// logFile is the debug log with its key. With no vault it has no key.
func logFile(env Env) (*debuglog.File, error) {
	key, id, err := env.vault().Subkey(debuglog.KeyLabel)
	f := &debuglog.File{Path: filepath.Join(env.ConfigDir, debuglog.FileName), Key: key, KeyID: id}
	if err == nil && key == nil {
		if _, serr := os.Stat(f.Path); serr == nil {
			err = errors.New("no vault holds the key of the debug log. Run vcs debug purge to remove it")
		}
	}
	return f, err
}

// readLog calls do with each record. With no vault and no log, there is none.
func readLog(env Env, do func(r debuglog.Record, line []byte) error) (debuglog.Info, error) {
	f, err := logFile(env)
	if err != nil || f.Key == nil {
		return debuglog.Info{}, err
	}
	info, err := f.Read(func(line []byte) error {
		var r debuglog.Record
		if err := json.Unmarshal(line, &r); err != nil {
			return err
		}
		return do(r, line)
	})
	if errors.Is(err, debuglog.ErrOtherKey) {
		err = fmt.Errorf("%w. No key opens it. Run vcs debug purge to remove it", err)
	}
	return info, err
}

// debugVerb runs vcs debug export, stats, and purge.
func debugVerb(v Verb, o opts, env Env) int {
	if len(o.pos) != 0 {
		return usage(env, v)
	}
	var times [3]time.Time
	for i, name := range []string{"since", "until", "before"} {
		var err error
		if times[i], err = env.logTime(o.flags[name]); err != nil {
			fprintf(env.Stderr, "vcs: %v\n", err)
			return usage(env, v)
		}
	}
	since, until, before := times[0], times[1], times[2]
	switch v.Name {
	case "export":
		kind, session := o.flags["kind"], o.flags["session"]
		if kind != "" && !slices.Contains(debuglog.Kinds, kind) {
			return usage(env, v)
		}
		_, err := readLog(env, func(r debuglog.Record, line []byte) error {
			if kind != "" && r.Kind != kind || session != "" && r.Session != session ||
				!since.IsZero() && r.Time.Before(since) || !until.IsZero() && !r.Time.Before(until) {
				return nil
			}
			_, err := fmt.Fprintf(env.Stdout, "%s\n", line)
			return err
		})
		if err != nil {
			return fail(env, err)
		}
	case "stats":
		count := map[string]int{}
		var oldest, newest time.Time
		info, err := readLog(env, func(r debuglog.Record, _ []byte) error {
			count[r.Kind]++
			if oldest.IsZero() || r.Time.Before(oldest) {
				oldest = r.Time
			}
			if r.Time.After(newest) {
				newest = r.Time
			}
			return nil
		})
		if err != nil {
			return fail(env, err)
		}
		row(env, "file", filepath.Join(env.ConfigDir, debuglog.FileName))
		row(env, "bytes", strconv.FormatInt(info.Size, 10))
		row(env, "frames", strconv.Itoa(info.Frames))
		if !oldest.IsZero() {
			row(env, "oldest", oldest.Format(time.RFC3339))
			row(env, "newest", newest.Format(time.RFC3339))
		}
		for _, k := range debuglog.Kinds {
			row(env, k, strconv.Itoa(count[k]))
		}
		if info.Cut {
			row(env, "cut", "the last frame is not whole. The next write removes it")
		}
	case "purge":
		if before.IsZero() {
			f := &debuglog.File{Path: filepath.Join(env.ConfigDir, debuglog.FileName)}
			if err := f.Remove(); err != nil {
				return fail(env, err)
			}
			fprintln(env.Stdout, "ok")
			return ExitOK
		}
		f, err := logFile(env)
		if err != nil {
			return fail(env, err)
		}
		removed := 0
		if f.Key != nil {
			removed, err = f.Keep(func(line []byte) bool {
				var r debuglog.Record
				return json.Unmarshal(line, &r) != nil || !r.Time.Before(before)
			})
			if err != nil {
				return fail(env, err)
			}
		}
		fprintf(env.Stdout, "removed %d\n", removed)
	}
	return ExitOK
}
