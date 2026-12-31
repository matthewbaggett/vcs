package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// `vcs subscribe` records the items that a session wants news of. `vcs subscribe wait` reads them
// all, with the read and compare steps of `vcs pr events`. See issue 309.

// subscription is one item and what the last read of it found.
type subscription struct {
	Kind string `json:"kind"` // pr, issue, branch, or repo
	Key  string `json:"key,omitempty"`
	// Branch is the head of a pull request that vcs subscribed, so that a push adds no branch item.
	Branch string     `json:"branch,omitempty"`
	Place  eventPlace `json:"place"`
}

func (s subscription) name() string { return strings.TrimSpace(s.Kind + " " + s.Key) }

func (s subscription) same(t subscription) bool { return s.Kind == t.Kind && s.Key == t.Key }

// eventKinds are the values that --on takes.
var eventKinds = []string{"comment", "review", "inline", "push", "check", "conflict", "merged", "closed", "opened", "release", "assigned", "review_requested"}

// subscriptionLife is how long a list lasts after the last command that used it.
const subscriptionLife = 7 * 24 * time.Hour

// repoReadLimit is the most issues, and the most pull requests, that a repo read looks at.
const repoReadLimit = 50

// subscriptionsPath names the list of one session. It lives in the git folder of the worktree, so
// two worktrees never share a list. The dir arguments go to git ahead of its verb, as in -C.
func subscriptionsPath(ctx context.Context, env Env, host, repo string, dir ...string) (string, error) {
	if env.Exec == nil {
		return "", fmt.Errorf("this build can't run git")
	}
	out, code := gitOut(ctx, env, append(dir, "rev-parse", "--path-format=absolute", "--git-dir")...)
	if code != 0 || !filepath.IsAbs(strings.TrimSpace(out)) {
		return "", fmt.Errorf("this folder is not a git repository")
	}
	session := env.Getenv("VCS_SESSION")
	if session == "" {
		session = env.Getenv("CLAUDE_CODE_SESSION_ID") + env.Getenv("OPENCODE_SESSION_ID")
	}
	sum := sha256.Sum256([]byte(host + "\n" + repo + "\n" + session))
	return filepath.Join(strings.TrimSpace(out), fmt.Sprintf("subscriptions-%x.json", sum[:8])), nil
}

func loadSubscriptions(env Env, path string) ([]subscription, error) {
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	if st, err := os.Stat(path); err == nil && now().Sub(st.ModTime()) > subscriptionLife {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []subscription
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("cannot read %s. Remove it to start again", path)
	}
	return list, nil
}

func saveSubscriptions(path string, list []subscription) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "subscriptions-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// subscriptionArg reads "pr 12", "issue 30", "branch x", or "repo".
func subscriptionArg(pos []string) (subscription, bool) {
	switch {
	case len(pos) == 1 && pos[0] == "repo":
		return subscription{Kind: "repo"}, true
	case len(pos) == 2 && (pos[0] == "pr" || pos[0] == "issue"):
		n, err := strconv.Atoi(pos[1])
		return subscription{Kind: pos[0], Key: strconv.Itoa(n)}, err == nil && n > 0
	case len(pos) == 2 && pos[0] == "branch":
		return subscription{Kind: "branch", Key: pos[1]}, pos[1] != "" && !strings.HasPrefix(pos[1], "-")
	}
	return subscription{}, false
}

// subscribeChange adds or removes one item. It reads nothing from the forge.
func subscribeChange(ctx context.Context, v Verb, env Env, o opts, host, repo string) int {
	item, ok := subscriptionArg(o.pos)
	if !ok {
		return usage(env, v)
	}
	path, err := subscriptionsPath(ctx, env, host, repo)
	if err != nil {
		return fail(env, err)
	}
	list, err := loadSubscriptions(env, path)
	if err != nil {
		return fail(env, err)
	}
	at := slices.IndexFunc(list, item.same)
	switch {
	case v.Noun == "subscribe" && at < 0:
		list = append(list, item)
	case v.Noun == "unsubscribe" && at >= 0:
		list = slices.Delete(list, at, at+1)
	case v.Noun == "unsubscribe":
		fprintf(env.Stderr, "vcs: no subscription to %s\n", item.name())
		return ExitFail
	}
	if err := saveSubscriptions(path, list); err != nil {
		return fail(env, err)
	}
	fprintln(env.Stdout, "ok")
	return ExitOK
}

func subscribeList(ctx context.Context, v Verb, env Env, o opts, host, repo string) int {
	if len(o.pos) != 0 {
		return usage(env, v)
	}
	path, err := subscriptionsPath(ctx, env, host, repo)
	if err != nil {
		return fail(env, err)
	}
	list, err := loadSubscriptions(env, path)
	if err != nil {
		return fail(env, err)
	}
	for _, s := range list {
		row(env, s.Kind, orDashStr(s.Key))
	}
	if len(list) > 0 {
		// A command that reads the list keeps it alive. A failure only shortens its life.
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return ExitOK
}

// autoSubscribe adds the item that a push or a new pull request made. It says nothing on a fault,
// because it must never break a command that worked.
func autoSubscribe(ctx context.Context, env Env, host, repo string, item subscription, dir ...string) {
	path, err := subscriptionsPath(ctx, env, host, repo, dir...)
	if err != nil {
		return
	}
	list, err := loadSubscriptions(env, path)
	if err != nil {
		return
	}
	switch item.Kind {
	case "pr":
		// The checks of the pull request are those of its branch, so one item is enough.
		list = slices.DeleteFunc(list, subscription{Kind: "branch", Key: item.Branch}.same)
	case "branch":
		if slices.ContainsFunc(list, func(s subscription) bool { return s.Kind == "pr" && s.Branch == item.Key }) {
			_ = saveSubscriptions(path, list)
			return
		}
	}
	if i := slices.IndexFunc(list, item.same); i < 0 {
		list = append(list, item)
	} else if item.Branch != "" {
		list[i].Branch = item.Branch
	}
	_ = saveSubscriptions(path, list)
}

// involved returns the events for a new assignment or review request of the signed-in user, and
// records both in the place. The first read of an item records them and reports none.
func involved(p *eventPlace, first bool, on prEvent, n int, me, author string, assignees, reviewers []string, trusted map[string]bool) []prEvent {
	var out []prEvent
	for _, c := range []struct {
		event string
		has   bool
	}{{"assigned", slices.Contains(assignees, me)}, {"review_requested", slices.Contains(reviewers, me)}} {
		key := c.event + ":" + strconv.Itoa(n)
		if c.has && !p.Seen[key] && !first {
			e := on
			e.V, e.Event = 1, c.event
			if c.event == "review_requested" {
				// The writer of a pull request can ask for a review, so the writer must count.
				ok := trusted[author]
				e.By, e.Trusted = author, &ok
			}
			out = append(out, e)
		}
		if c.has {
			p.Seen[key] = true
		} else {
			delete(p.Seen, key)
		}
	}
	return out
}

// subscriber reads the items of one wait.
type subscriber struct {
	c       forge.Client
	fr      forge.FeedbackReader
	er      forge.EventReader
	rd      forge.Reader
	env     Env
	remote  string
	foreign bool
	self    string // "" keeps your own text
	me      string // the signed-in login
	// warned stops a second message about the list of people who count.
	warned bool
}

func (w *subscriber) trusted(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	logins, err := w.er.Assignees(ctx)
	if err != nil && !w.warned {
		w.warned = true
		fprintf(w.env.Stderr, "vcs: subscribe: cannot read who counts, so no text counts: %v\n", err)
	}
	for _, l := range logins {
		out[l] = true
	}
	return out
}

// poll reads one item and returns the events that its place does not hold.
func (w *subscriber) poll(ctx context.Context, s *subscription) ([]prEvent, error) {
	if s.Place.Seen == nil {
		s.Place.Seen = map[string]bool{}
	}
	switch s.Kind {
	case "pr":
		n, _ := strconv.Atoi(s.Key)
		src := &eventSource{c: w.c, fr: w.fr, er: w.er, env: w.env, n: n, remote: w.remote, foreign: w.foreign, self: w.self, warned: w.warned}
		first := s.Place.State == ""
		list, err := src.poll(ctx, &s.Place)
		w.warned = src.warned
		if err != nil || s.Place.State != "open" {
			return list, err
		}
		people, err := w.er.People(ctx, n)
		if err != nil {
			return nil, err
		}
		return append(list, involved(&s.Place, first, prEvent{PR: n}, n, w.me, people.Author, people.Assignees, people.Reviewers, w.trusted(ctx))...), nil
	case "issue":
		return w.issue(ctx, s)
	case "branch":
		return w.branch(ctx, s)
	case "repo":
		return w.repo(ctx, s)
	}
	return nil, fmt.Errorf("unknown kind of subscription %q", s.Kind)
}

func (w *subscriber) issue(ctx context.Context, s *subscription) ([]prEvent, error) {
	n, _ := strconv.Atoi(s.Key)
	issue, err := w.rd.IssueView(ctx, n)
	if err != nil {
		return nil, err
	}
	rows, err := w.er.Comments(ctx, n)
	if err != nil {
		return nil, err
	}
	snap := prSnapshot{PR: n, Rows: rows, Trusted: w.trusted(ctx), Watch: forge.WatchState{State: issue.State}}
	first := s.Place.State == ""
	list := s.Place.compare(snap, w.self)
	for i := range list {
		list[i].PR, list[i].On, list[i].Issue = 0, 0, n
	}
	if issue.State == "open" {
		list = append(list, involved(&s.Place, first, prEvent{Issue: n}, n, w.me, "", issue.Assignees, nil, nil)...)
	}
	return list, nil
}

// branch reads the runs of the newest commit of a branch.
func (w *subscriber) branch(ctx context.Context, s *subscription) ([]prEvent, error) {
	runs, err := w.c.CIRuns(ctx, forge.RunFilter{Branch: s.Key, Limit: 30})
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	ws := forge.WatchState{State: "open", HeadSHA: runs[0].SHA}
	seen := map[string]bool{}
	for _, r := range runs {
		// The list is newest first, so the first run of a workflow is its latest one.
		if r.SHA != ws.HeadSHA || (r.Workflow != "" && seen[r.Workflow]) {
			continue
		}
		seen[r.Workflow] = true
		status := "pending"
		switch r.Status {
		case "success", "skipped":
			status = "success"
		case "failure", "cancelled", "error":
			status = "failure"
		}
		ws.Checks = append(ws.Checks, forge.Check{Context: r.Workflow, Status: status})
	}
	list := s.Place.compare(prSnapshot{Watch: ws}, w.self)
	for i := range list {
		list[i].Branch = s.Key
	}
	return list, nil
}

// repo reports what is new in the repository since the first read.
func (w *subscriber) repo(ctx context.Context, s *subscription) ([]prEvent, error) {
	f := forge.ListFilter{State: "open", Limit: repoReadLimit}
	issues, err := w.rd.IssueList(ctx, f)
	if err != nil {
		return nil, err
	}
	prs, err := w.rd.PRList(ctx, f)
	if err != nil {
		return nil, err
	}
	var releases []forge.Release
	if rm, ok := w.c.(forge.ReleaseManager); ok {
		if releases, err = rm.ReleaseList(ctx, 20); err != nil {
			return nil, err
		}
	}
	trusted := w.trusted(ctx)
	// The first read records what is there, and reports none of it.
	first := s.Place.State == ""
	s.Place.State = "open"
	var out []prEvent
	high := s.Place.Max
	opened := func(e prEvent, n int, by, title string) {
		high = max(high, n)
		if first || n <= s.Place.Max || (w.self != "" && by == w.self) {
			return
		}
		ok := trusted[by]
		e.V, e.Event, e.By, e.Trusted, e.Quoted = 1, "opened", by, &ok, clip(title)
		out = append(out, e)
	}
	for _, i := range issues {
		opened(prEvent{Issue: i.Number, URL: i.URL}, i.Number, i.Author, i.Title)
		out = append(out, involved(&s.Place, first, prEvent{Issue: i.Number, URL: i.URL}, i.Number, w.me, i.Author, i.Assignees, nil, trusted)...)
	}
	for _, p := range prs {
		opened(prEvent{PR: p.Number}, p.Number, p.Author, p.Title)
		out = append(out, involved(&s.Place, first, prEvent{PR: p.Number}, p.Number, w.me, p.Author, p.Assignees, p.Reviewers, trusted)...)
	}
	s.Place.Max = high
	for _, r := range releases {
		key := "release:" + r.Tag
		if r.Draft || s.Place.Seen[key] {
			continue
		}
		s.Place.Seen[key] = true
		if !first {
			// Only a person with write access can publish a release, so it needs action.
			out = append(out, prEvent{V: 1, Event: "release", Tag: r.Tag, URL: r.URL, Quoted: clip(r.Title)})
		}
	}
	return out, nil
}

// keepSubscriptions writes the places back. It reads the list again first, so an item that
// another command added or dropped during the read stays that way.
func keepSubscriptions(env Env, path string, read []subscription) error {
	list, err := loadSubscriptions(env, path)
	if err != nil {
		return err
	}
	out := list[:0]
	for _, s := range list {
		if i := slices.IndexFunc(read, s.same); i >= 0 {
			s.Place = read[i].Place
		}
		// A merged or closed item has no more news.
		if s.Kind != "repo" && s.Kind != "branch" && s.Place.State != "" && s.Place.State != "open" {
			continue
		}
		out = append(out, s)
	}
	return saveSubscriptions(path, out)
}

// subscribeWait reads each item in turn, and returns at the first round with an event that needs
// action. With --follow it stays up.
func subscribeWait(ctx context.Context, v Verb, c forge.Client, env Env, o opts, host, repo string) int {
	interval, ok1 := intFlag(o, "interval", 60)
	timeout, ok2 := intFlag(o, "timeout", 3600)
	if len(o.pos) != 0 || !ok1 || !ok2 || interval < 1 {
		return usage(env, v)
	}
	var on []string
	if f := o.flags["on"]; f != "" {
		on = strings.Split(f, ",")
		for _, k := range on {
			if !slices.Contains(eventKinds, k) {
				fprintf(env.Stderr, "vcs: --on takes %s\n", strings.Join(eventKinds, ","))
				return ExitUsage
			}
		}
	}
	fr, ok1 := c.(forge.FeedbackReader)
	er, ok2 := c.(forge.EventReader)
	rd, ok3 := c.(forge.Reader)
	if !ok1 || !ok2 || !ok3 {
		fprintln(env.Stderr, "vcs: this host has no subscriptions yet")
		return ExitUnavailable
	}
	remote := o.flags["remote"]
	if remote == "" {
		remote = "origin"
	}
	path, err := subscriptionsPath(ctx, env, host, repo)
	if err != nil {
		return fail(env, err)
	}
	w := &subscriber{c: c, fr: fr, er: er, rd: rd, env: env, remote: remote, foreign: foreignFolder(ctx, env, remote, o)}
	if w.me, err = fr.CurrentUser(ctx); err != nil {
		return fail(env, err)
	}
	if o.flags["include-self"] != "true" {
		w.self = w.me
	}
	sleep := env.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) {
			select {
			case <-ctx.Done():
			case <-time.After(d):
			}
		}
	}
	follow := o.flags["follow"] == "true"
	enc := json.NewEncoder(env.Stdout)
	enc.SetEscapeHTML(false)
	for waited := 0; ; waited += interval {
		items, err := loadSubscriptions(env, path)
		if err != nil {
			return fail(env, err)
		}
		if len(items) == 0 {
			fprintln(env.Stderr, "vcs: nothing to wait on. Add an item with vcs subscribe")
			return ExitClosed
		}
		wake := false
		// The repo item and the item itself can both find one assignment or review request.
		printed := map[string]bool{}
		for i := range items {
			events, err := w.poll(ctx, &items[i])
			if err != nil {
				// Keep what the earlier items found, so that none repeats without need.
				_ = keepSubscriptions(env, path, items[:i])
				fprintf(env.Stderr, "vcs: subscribe: cannot read %s\n", items[i].name())
				return fail(env, err)
			}
			for _, e := range events {
				if on != nil && !slices.Contains(on, e.Event) {
					continue
				}
				if e.Event == "assigned" || e.Event == "review_requested" {
					key := fmt.Sprintf("%s:%d:%d", e.Event, e.PR, e.Issue)
					if printed[key] {
						continue
					}
					printed[key] = true
				}
				if err := enc.Encode(e); err != nil {
					return fail(env, err)
				}
				env.debugEvent(o.atHost, e)
				wake = wake || e.wakes()
			}
		}
		// The places go to disk after the print, so a stop repeats an event and loses none.
		if err := keepSubscriptions(env, path, items); err != nil {
			return fail(env, err)
		}
		switch {
		case wake && !follow:
			return ExitOK
		case waited >= timeout || ctx.Err() != nil:
			return ExitTimeout
		}
		sleep(ctx, time.Duration(interval)*time.Second)
	}
}
