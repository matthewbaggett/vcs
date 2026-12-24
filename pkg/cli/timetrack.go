package cli

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/timer"
)

var durationRe = regexp.MustCompile(`^(?:([0-9]+)h)?(?:([0-9]+)m)?(?:([0-9]+)s)?$`)

// parseDuration reads hours, minutes, and seconds, each optional, in that order. For example
// 1h25m, 90m, 45s, or 2h5m30s. It returns false for an empty text, a bad text, or zero.
func parseDuration(s string) (int64, bool) {
	m := durationRe.FindStringSubmatch(s)
	if s == "" || m == nil {
		return 0, false
	}
	var total int64
	for i, unit := range []int64{3600, 60, 1} {
		if m[i+1] == "" {
			continue
		}
		n, err := strconv.ParseInt(m[i+1], 10, 64)
		if err != nil {
			return 0, false
		}
		total += n * unit
	}
	return total, total > 0
}

// hms prints seconds as 1h25m0s. It always has all three parts.
func hms(sec int64) string {
	return fmt.Sprintf("%dh%dm%ds", sec/3600, sec%3600/60, sec%60)
}

// timeCheck checks the arguments of the time and stopwatch verbs. It returns an exit code, or -1 to go on.
func timeCheck(env Env, v Verb, o opts) int {
	switch v.Noun + " " + v.Name {
	case "time add":
		if len(o.pos) != 2 || !isNum(o.pos[0]) {
			return usage(env, v)
		}
		if _, ok := parseDuration(o.pos[1]); !ok {
			return usage(env, v)
		}
	case "time list", "time total":
		if len(o.pos) > 1 || (len(o.pos) == 1 && !isNum(o.pos[0])) {
			return usage(env, v)
		}
	case "stopwatch list", "stopwatch records":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
	case "stopwatch start", "stopwatch stop", "stopwatch cancel":
		if len(o.pos) != 1 || !isNum(o.pos[0]) {
			return usage(env, v)
		}
		if n, err := strconv.Atoi(o.pos[0]); err != nil || n < 1 {
			return usage(env, v)
		}
	}
	return -1
}

func now(env Env) time.Time {
	if env.Now != nil {
		return env.Now()
	}
	return time.Now()
}

// stopwatchChange runs start, stop, and cancel. A driver with a stopwatch gets the call.
// For any other driver, vcs keeps the timer on the machine.
func stopwatchChange(ctx context.Context, v Verb, c forge.Client, env Env, o opts, host, repo string) int {
	n, _ := strconv.Atoi(o.pos[0])
	num := strconv.Itoa(n)
	done := map[string]string{"start": "started", "stop": "stopped", "cancel": "cancelled"}[v.Name]
	if sw, ok := c.(forge.Stopwatcher); ok {
		act := map[string]func(context.Context, int) error{"start": sw.StopwatchStart, "stop": sw.StopwatchStop, "cancel": sw.StopwatchCancel}[v.Name]
		if err := act(ctx, n); err != nil {
			code := fail(env, err)
			noToken(ctx, env, host, repo, code)
			return code
		}
		row(env, done, num, "forge")
		return ExitOK
	}

	store := timer.Store{Dir: env.ConfigDir}
	key := timer.Key{Host: host, Repo: repo, Issue: n}
	switch v.Name {
	case "start":
		if err := store.Start(key, now(env)); err != nil {
			return fail(env, err)
		}
		row(env, done, num, "local")
		fprintf(env.Stderr, "vcs: %s has no timer, so vcs keeps it on this machine. Others cannot see it\n", host)
	case "cancel":
		if err := store.Cancel(key); err != nil {
			return fail(env, err)
		}
		row(env, done, num, "local")
	default:
		where := "local"
		var send func(int64) error
		if ta, ok := c.(forge.TimeAdder); ok {
			where = "forge"
			send = func(seconds int64) error {
				_, err := ta.TimeAdd(ctx, n, seconds)
				return err
			}
		}
		rec, err := store.Stop(key, now(env), send)
		if err != nil {
			return fail(env, err)
		}
		row(env, done, num, where, strconv.FormatInt(rec.Seconds, 10), hms(rec.Seconds))
		if send == nil {
			fprintf(env.Stderr, "vcs: %s holds no time entries. The record is in %s, on this machine only. Others cannot see it\n", host, store.Path())
		}
	}
	return ExitOK
}

// stopwatchList prints the stopwatches of the forge, and then the timers of this machine.
func stopwatchList(ctx context.Context, c forge.Client, env Env, o opts) int {
	var ws []forge.Stopwatch
	if tt, ok := c.(forge.TimeTracker); ok {
		var err error
		if ws, err = tt.StopwatchList(ctx); err != nil {
			return fail(env, err)
		}
	}
	local, err := timer.Store{Dir: env.ConfigDir}.Running()
	if err != nil {
		return fail(env, err)
	}
	for _, w := range ws {
		row(env, w.Repo, strconv.Itoa(w.Issue), strconv.FormatInt(w.Seconds, 10), w.Created)
	}
	for _, t := range local {
		secs := max(0, int64(now(env).Sub(t.Started)/time.Second))
		row(env, t.Repo, strconv.Itoa(t.Issue), strconv.FormatInt(secs, 10), t.Started.UTC().Format(time.RFC3339), "local:"+t.Host)
	}
	if o.flags["check"] == "true" && len(ws)+len(local) > 0 {
		return ExitFound
	}
	return ExitOK
}

// stopwatchRecords prints the stopped timers that this machine keeps. It calls no forge.
func stopwatchRecords(env Env) int {
	recs, err := timer.Store{Dir: env.ConfigDir}.Records()
	if err != nil {
		return fail(env, err)
	}
	for _, r := range recs {
		row(env, r.Repo, strconv.Itoa(r.Issue), strconv.FormatInt(r.Seconds, 10), hms(r.Seconds),
			r.Started.UTC().Format(time.RFC3339), r.Stopped.UTC().Format(time.RFC3339), "local:"+r.Host)
	}
	return ExitOK
}
