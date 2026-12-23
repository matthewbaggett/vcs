package cli

// The commits that a push sent, so that a later command can say that a run of one turned red
// while nothing watched.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

const (
	pendingFile = "pushed.json"
	pendingAge  = 24 * time.Hour
	pendingMost = 20
)

// pendingWait is the most that a command waits for the forge before it goes on.
var pendingWait = 2 * time.Second

type pushed struct {
	Host string    `json:"host"`
	Repo string    `json:"repo"`
	Ref  string    `json:"ref"`
	SHA  string    `json:"sha"`
	At   time.Time `json:"at"`
	Told []int64   `json:"told,omitempty"` // runs that the user saw as red
}

func readPending(env Env) []pushed {
	if env.WatchDir == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(env.WatchDir, pendingFile))
	if err != nil {
		return nil
	}
	var list []pushed
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

// writePending replaces the file in one rename. A fault leaves the old file, and no command
// fails for it.
func writePending(env Env, list []pushed) {
	if env.WatchDir == "" || os.MkdirAll(env.WatchDir, 0o700) != nil {
		return
	}
	if len(list) > pendingMost {
		list = list[len(list)-pendingMost:]
	}
	data, err := json.Marshal(list)
	if err != nil {
		return
	}
	path := filepath.Join(env.WatchDir, pendingFile)
	tmp := fmt.Sprintf("%s.%d", path, os.Getpid())
	if os.WriteFile(tmp, data, 0o600) != nil || os.Rename(tmp, path) != nil {
		_ = os.Remove(tmp)
	}
}

// rememberPush stores the commit that a push sent to a branch or a tag.
func rememberPush(env Env, p pushed) {
	_, now := clock(env)
	p.At = now()
	list := slices.DeleteFunc(readPending(env), func(o pushed) bool {
		return o.Host == p.Host && o.Repo == p.Repo && o.Ref == p.Ref
	})
	writePending(env, append(list, p))
}

// sawRed marks runs that a watch already showed, so that no later command repeats them.
func sawRed(env Env, runs []int64) {
	if len(runs) == 0 {
		return
	}
	list := readPending(env)
	for i := range list {
		list[i].Told = append(list[i].Told, runs...)
	}
	writePending(env, list)
}

// quiet says whether a command must not look for red runs: in CI, inside a git hook, and for
// the verbs that hooks call or that watch by themselves.
func quiet(env Env, args []string) bool {
	if env.WatchDir == "" || env.Getenv == nil || len(args) == 0 {
		return true
	}
	for _, v := range []string{"CI", "GITHUB_ACTIONS", "FORGEJO_ACTIONS", "GIT_DIR", "GIT_INDEX_FILE", "GIT_EXEC_PATH"} {
		if env.Getenv(v) != "" {
			return true
		}
	}
	switch args[0] {
	case "help", "--help", "-h", "version", "--version", "hooks", "lexi", "alex", "vale", "docs", "site":
		return true
	}
	return len(args) > 1 && args[1] == "watch"
}

// tellRed prints one line for each run of a stored push that turned red, once. It gives the
// forge a short time, and any fault or delay prints nothing.
func tellRed(ctx context.Context, env Env, args []string) {
	if quiet(env, args) {
		return
	}
	list := readPending(env)
	if len(list) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, pendingWait)
	defer cancel()
	type answer struct {
		list  []pushed
		lines []string
	}
	got := make(chan answer, 1)
	go func() {
		left, lines := checkPushed(ctx, env, list)
		got <- answer{left, lines}
	}()
	select {
	case a := <-got:
		for _, l := range a.lines {
			fprintln(env.Stderr, l)
		}
		writePending(env, a.list)
	case <-ctx.Done():
	}
}

// checkPushed asks the forge for the runs of each stored commit. It returns the entries that
// can still change, and the lines to print.
func checkPushed(ctx context.Context, env Env, list []pushed) (left []pushed, lines []string) {
	_, now := clock(env)
	newClient := env.QuietClient
	if newClient == nil {
		newClient = env.NewClient
	}
	for _, p := range list {
		if now().Sub(p.At) > pendingAge || newClient == nil {
			continue
		}
		c, err := newClient(p.Host, p.Repo)
		if err != nil {
			left = append(left, p)
			continue
		}
		runs, err := c.CIRuns(ctx, forge.RunFilter{SHA: p.SHA})
		if err != nil {
			left = append(left, p)
			continue
		}
		done := len(runs) > 0
		for _, r := range runs {
			done = done && finished(r.Status)
			if red(r.Status) && !slices.Contains(p.Told, r.ID) {
				p.Told = append(p.Told, r.ID)
				lines = append(lines, fmt.Sprintf("red: run %d of %s on %s/%s. See vcs ci jobs %d --host %s --repo %s", r.ID, p.Ref, p.Host, p.Repo, r.ID, p.Host, p.Repo))
			}
		}
		if !done {
			left = append(left, p)
		}
	}
	return left, lines
}
