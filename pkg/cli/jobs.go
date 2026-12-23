package cli

// The runs and jobs of one commit, as ci watch and pr watch follow them.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// noRunWait is how long ci watch waits for the first run of a commit, in seconds.
const noRunWait = 180

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// finished says whether a run or a job can change no more.
func finished(status string) bool {
	switch status {
	case "success", "failure", "error", "cancelled", "skipped", "neutral", "action_required":
		return true
	}
	return false
}

func red(status string) bool { return status == "failure" || status == "error" }

// passed says whether a finished status counts for a green result.
func passed(status string) bool {
	return status == "success" || status == "skipped" || status == "neutral"
}

// jobTracker remembers the state of each job, so that only a change makes a line.
type jobTracker struct {
	jobs map[string]string
	done map[int64]bool // runs whose jobs can change no more
	red  []int64        // runs that a line showed as red
	draw *opts          // draw the graph of a run when a job changes, if the flags ask
}

// jobState is what one poll of a commit found.
type jobState struct {
	runs    int
	changed bool
	done    bool // no run and no job can change more
	bad     bool // a finished run or job did not pass
}

// poll reads the runs of a commit, and prints one line for each job that changed state.
func (t *jobTracker) poll(ctx context.Context, c forge.Client, env Env, sha, stamp string) (jobState, error) {
	if t.jobs == nil {
		t.jobs, t.done = map[string]string{}, map[int64]bool{}
	}
	st := jobState{done: true}
	runs, err := c.CIRuns(ctx, forge.RunFilter{SHA: sha})
	if err != nil {
		return st, err
	}
	st.runs = len(runs)
	for i := len(runs) - 1; i >= 0; i-- { // oldest first
		r := runs[i]
		if !finished(r.Status) {
			st.done = false
		} else if !passed(r.Status) {
			st.bad = true
		}
		if t.done[r.ID] {
			continue
		}
		jobs, err := c.CIJobs(ctx, r.ID)
		if err != nil {
			return st, err
		}
		all, moved := finished(r.Status), false
		for _, j := range jobs {
			if !finished(j.Status) {
				st.done, all = false, false
			}
			key := fmt.Sprintf("%d/%d/%d", r.ID, j.ID, j.Attempt)
			if t.jobs[key] == j.Status {
				continue
			}
			t.jobs[key], st.changed, moved = j.Status, true, true
			line := fmt.Sprintf("%s run %d %s: %s", stamp, r.ID, j.Name, j.Status)
			if red(j.Status) {
				st.bad = true
				t.red = append(t.red, r.ID)
				if !j.NoLog {
					line += fmt.Sprintf("  (vcs ci log %d --tail 80)", j.ID)
				}
			}
			fprintln(env.Stdout, line)
		}
		if moved && t.draw != nil && wantGraph(env, *t.draw) {
			printGraph(ctx, c, env, r.ID, jobs)
		}
		t.done[r.ID] = all
	}
	return st, nil
}

// commitOf finds the commit of a branch, a tag, or a commit id. The copy of origin wins over a
// local branch of the same name, because CI ran what origin holds.
func commitOf(ctx context.Context, env Env, ref string) (string, bool) {
	if fullSHA.MatchString(ref) {
		return ref, true
	}
	if env.Exec == nil || strings.HasPrefix(ref, "-") {
		return "", false
	}
	for _, name := range []string{"refs/remotes/origin/" + ref, ref} {
		if out, code := gitOut(ctx, env, "rev-parse", "--verify", "--quiet", name+"^{commit}"); code == 0 {
			return strings.TrimSpace(out), true
		}
	}
	return "", false
}

// ciWatch follows the runs of one commit until each one ends.
func ciWatch(ctx context.Context, c forge.Client, env Env, o opts) int {
	ref := "HEAD"
	if len(o.pos) == 1 {
		ref = o.pos[0]
	}
	sha, ok := commitOf(ctx, env, ref)
	if !ok {
		fprintf(env.Stderr, "vcs: no commit for %q. Give a branch, a tag, or a full commit id\n", ref)
		return ExitFail
	}
	interval, _ := intFlag(o, "interval", 30)
	timeout, _ := intFlag(o, "timeout", 3600)
	sleep, now := clock(env)
	result := func(code int, text string) int {
		fprintf(env.Stdout, "RESULT: %s\n", text)
		return code
	}
	t := jobTracker{draw: &o}
	for waited := 0; ; waited += interval {
		st, err := t.poll(ctx, c, env, sha, now().UTC().Format(time.RFC3339))
		if errors.Is(err, forge.ErrUnsupported) {
			fprintln(env.Stderr, "vcs: this forge cannot list the jobs of a run")
			return ExitUnavailable
		}
		if err != nil {
			return fail(env, err)
		}
		sawRed(env, t.red)
		// One more poll with no change catches a run that the server adds late.
		if st.runs > 0 && st.done && !st.changed {
			if st.bad {
				return result(ExitFail, "a run did not pass")
			}
			return result(ExitOK, "every run passed")
		}
		if st.runs == 0 && waited >= min(timeout, noRunWait) {
			return result(ExitTimeout, "no run started for "+sha[:7])
		}
		if waited >= timeout || ctx.Err() != nil {
			return result(ExitTimeout, fmt.Sprintf("timeout after %ds", timeout))
		}
		sleep(ctx, time.Duration(interval)*time.Second)
	}
}

// clock gives the sleep and the time of a watch.
func clock(env Env) (func(context.Context, time.Duration), func() time.Time) {
	sleep := env.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) {
			select {
			case <-ctx.Done():
			case <-time.After(d):
			}
		}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	return sleep, now
}
