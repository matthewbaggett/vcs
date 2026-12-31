package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// quoteLimit is the most characters that one event line quotes.
const quoteLimit = 500

// prEvent is one line of `vcs pr events`. The format is a contract. See docs/Plans/pr-events.md.
type prEvent struct {
	V       int    `json:"v"`
	Event   string `json:"event"`
	PR      int    `json:"pr,omitempty"`
	Issue   int    `json:"issue,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Tag     string `json:"tag,omitempty"`
	On      int    `json:"on,omitempty"`
	By      string `json:"by,omitempty"`
	Trusted *bool  `json:"trusted,omitempty"`
	URL     string `json:"url,omitempty"`
	Head    string `json:"head,omitempty"`
	State   string `json:"state,omitempty"`
	Quoted  string `json:"quoted,omitempty"`
}

// wakes tells whether an event needs action.
func (e prEvent) wakes() bool {
	if e.Trusted != nil {
		return *e.Trusted
	}
	return e.Event != "push"
}

// eventPlace is what a watch keeps between two runs.
type eventPlace struct {
	Seen     map[string]bool `json:"seen"`
	Head     string          `json:"head"`
	CI       string          `json:"ci"`
	Conflict bool            `json:"conflict"`
	State    string          `json:"state"`
	// Max is the highest issue or pull request number that a repo subscription saw.
	Max int `json:"max,omitempty"`
}

var closingWord = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:es|ed)?|resolve[sd]?):?\s+#([0-9]+)\b`)

// linkedIssues returns the issues that the text of a pull request closes.
func linkedIssues(body string, pr int) []int {
	var out []int
	seen := map[int]bool{pr: true}
	for _, m := range closingWord.FindAllStringSubmatch(body, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func clip(s string) string {
	if utf8.RuneCountInString(s) <= quoteLimit {
		return s
	}
	return string([]rune(s)[:quoteLimit]) + "…"
}

func placePath(ctx context.Context, env Env, repo string, n int) (string, error) {
	out, code := gitOut(ctx, env, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if code != 0 {
		return "", fmt.Errorf("this folder is not a git repository")
	}
	name := fmt.Sprintf("events-%s-%d.json", strings.NewReplacer("/", "-", ":", "-").Replace(repo), n)
	return filepath.Join(strings.TrimSpace(out), name), nil
}

func loadPlace(path string) (eventPlace, error) {
	p := eventPlace{}
	raw, err := os.ReadFile(path)
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return p, err
	default:
		if err := json.Unmarshal(raw, &p); err != nil {
			return p, fmt.Errorf("cannot read %s. Remove it to start again", path)
		}
	}
	if p.Seen == nil {
		p.Seen = map[string]bool{}
	}
	return p, nil
}

func (p eventPlace) save(path string) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

type eventSource struct {
	c       forge.Client
	fr      forge.FeedbackReader
	er      forge.EventReader
	env     Env
	n       int
	remote  string
	foreign bool
	self    string // "" keeps your own text
	warned  bool
	from    *shared // the watcher, or nil
}

// prSnapshot is what one read of the forge finds about a pull request.
type prSnapshot struct {
	PR      int
	Rows    []forge.FeedbackRow // of the pull request and of its linked issues, oldest first
	Trusted map[string]bool     // the logins that count
	Watch   forge.WatchState
	// Conflicted holds the conflicted files of an open pull request.
	Conflicted []string
	// LocalMerge means that the read did not fill Conflicted, so git has to find it.
	LocalMerge bool
}

// poll reads the pull request once and returns the events that the place does not hold. It
// records them in the place.
func (s *eventSource) poll(ctx context.Context, p *eventPlace) ([]prEvent, error) {
	snap, ok := s.from.latest(ctx)
	var err error
	if !ok {
		if snap, err = s.read(ctx); err != nil {
			return nil, err
		}
	}
	switch {
	case !snap.LocalMerge:
	// The watcher does not know the folder of the client, so it can leave this to a folder of
	// another repo. The conflict list of the server stands in.
	case s.foreign:
		st, err := s.c.PRStatus(ctx, s.n)
		if err != nil {
			return nil, err
		}
		snap.Conflicted = st.ConflictedFiles
	default:
		if snap.Conflicted, err = mergeConflicts(ctx, s.env, s.remote, snap.Watch.Base, s.n); err != nil {
			return nil, err
		}
	}
	return p.compare(snap, s.self), nil
}

// read is the read step of a poll. It reads the forge, and does not run git.
func (s *eventSource) read(ctx context.Context) (prSnapshot, error) {
	snap := prSnapshot{PR: s.n, Trusted: map[string]bool{}}
	rows, err := s.fr.Feedback(ctx, s.n)
	if err != nil {
		return snap, err
	}
	body, err := s.er.PRBody(ctx, s.n)
	if err != nil {
		return snap, err
	}
	for _, issue := range linkedIssues(body, s.n) {
		more, err := s.er.Comments(ctx, issue)
		if err != nil {
			// The text can name a number that does not exist. That must not stop the watch.
			fprintf(s.env.Stderr, "vcs: pr events: cannot read the comments of #%d: %v\n", issue, err)
			continue
		}
		rows = append(rows, more...)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Created < rows[j].Created })
	snap.Rows = rows

	logins, err := s.er.Assignees(ctx)
	if err != nil && !s.warned {
		s.warned = true
		fprintf(s.env.Stderr, "vcs: pr events: cannot read who counts, so no text counts: %v\n", err)
	}
	for _, l := range logins {
		snap.Trusted[l] = true
	}

	ws, conflicted, fromServer, err := watchState(ctx, s.c, s.n)
	if err != nil {
		return snap, err
	}
	snap.Watch, snap.Conflicted = ws, conflicted
	if ws.State != "open" || fromServer {
		return snap, nil
	}
	if !s.foreign {
		snap.LocalMerge = true
		return snap, nil
	}
	// The folder belongs to another repo, so the conflict list of the server stands in.
	st, err := s.c.PRStatus(ctx, s.n)
	if err != nil {
		return snap, err
	}
	snap.Conflicted = st.ConflictedFiles
	return snap, nil
}

// compare is the compare step of a poll. It returns the events of the snapshot that the place
// does not hold, and records them in the place. It reads nothing. A self of "" keeps your own
// text.
func (p *eventPlace) compare(snap prSnapshot, self string) []prEvent {
	var out []prEvent
	for _, r := range snap.Rows {
		key := fmt.Sprintf("%s:%d:%d", r.Kind, r.PR, r.ID)
		if p.Seen[key] {
			continue
		}
		p.Seen[key] = true
		if self != "" && ownText(r, self) {
			continue
		}
		ok := snap.Trusted[r.User]
		e := prEvent{V: 1, Event: r.Kind, PR: snap.PR, On: r.PR, By: r.User, Trusted: &ok, URL: r.URL, Quoted: clip(r.Body)}
		if r.State != "-" {
			e.State = r.State
		}
		out = append(out, e)
	}

	ws := snap.Watch
	if ws.State != "open" {
		if p.State != ws.State {
			p.State = ws.State
			out = append(out, prEvent{V: 1, Event: ws.State, PR: snap.PR})
		}
		return out
	}
	p.State = ws.State
	head := ws.HeadSHA
	if len(head) > 7 {
		head = head[:7]
	}
	if head != p.Head {
		if p.Head != "" {
			out = append(out, prEvent{V: 1, Event: "push", PR: snap.PR, Head: head})
		}
		p.Head, p.CI = head, ""
	}
	if ci := endedCI(ws); ci != p.CI {
		p.CI = ci
		if ci != "" {
			out = append(out, prEvent{V: 1, Event: "check", PR: snap.PR, Head: head, State: ci})
		}
	}
	if has := len(snap.Conflicted) > 0; has != p.Conflict {
		p.Conflict = has
		if has {
			out = append(out, prEvent{V: 1, Event: "conflict", PR: snap.PR})
		}
	}
	return out
}

// endedCI returns failure or success for checks that have an end, and "" while they run.
func endedCI(ws forge.WatchState) string {
	pending := false
	for _, ck := range ws.Checks {
		switch ck.Status {
		case "failure", "error":
			return "failure"
		case "pending":
			pending = true
		}
	}
	for _, pattern := range ws.Required {
		found := false
		for _, ck := range ws.Checks {
			found = found || glob(pattern, ck.Context)
		}
		pending = pending || !found
	}
	if pending || len(ws.Checks) == 0 {
		return ""
	}
	return "success"
}

// events prints the new events of one pull request, and returns at the first one that needs
// action. With --follow it stays up until the pull request closes.
func events(ctx context.Context, c forge.Client, env Env, n int, o opts) int {
	fr, ok1 := c.(forge.FeedbackReader)
	er, ok2 := c.(forge.EventReader)
	if !ok1 || !ok2 {
		fprintln(env.Stderr, "vcs: this host has no pr events yet")
		return ExitUnavailable
	}
	if env.Exec == nil {
		fprintln(env.Stderr, "vcs: this build can't run git")
		return ExitUnavailable
	}
	remote := o.flags["remote"]
	if remote == "" {
		remote = "origin"
	}
	repo := o.repo
	if repo == "" {
		if out, code := gitOut(ctx, env, "remote", "get-url", remote); code == 0 {
			_, repo, _ = forge.ParseRemote(strings.TrimSpace(out))
		}
	}
	path, err := placePath(ctx, env, repo, n)
	if err != nil {
		return fail(env, err)
	}
	place, err := loadPlace(path)
	if err != nil {
		return fail(env, err)
	}
	src := &eventSource{c: c, fr: fr, er: er, env: env, n: n, remote: remote, foreign: foreignFolder(ctx, env, remote, o)}
	if o.flags["include-self"] != "true" {
		if src.self, err = fr.CurrentUser(ctx); err != nil {
			return fail(env, err)
		}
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
	interval, _ := intFlag(o, "interval", 30)
	timeout, _ := intFlag(o, "timeout", 3600)
	follow := o.flags["follow"] == "true"
	from, leave := followShared(ctx, env, c, o, n, interval)
	defer leave()
	src.from = from
	enc := json.NewEncoder(env.Stdout)
	enc.SetEscapeHTML(false)
	for waited := 0; ; waited += interval {
		list, err := src.poll(ctx, &place)
		if err != nil {
			return fail(env, err)
		}
		wake := false
		for _, e := range list {
			if err := enc.Encode(e); err != nil {
				return fail(env, err)
			}
			env.debugEvent(o.atHost, e)
			wake = wake || e.wakes()
		}
		// The place goes to disk after the print, so a stop repeats an event and loses none.
		if err := place.save(path); err != nil {
			return fail(env, err)
		}
		closed := place.State != "open"
		switch {
		case wake && (!follow || closed):
			return ExitOK
		case closed:
			return ExitClosed
		case waited >= timeout || ctx.Err() != nil:
			return ExitTimeout
		}
		sleep(ctx, time.Duration(interval)*time.Second)
	}
}
