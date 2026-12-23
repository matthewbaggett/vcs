package cli

// ci graph draws the jobs of one run as a tree on a time axis. Piped, it prints rows. It reads a
// run with the reader of the job graph in graph.go.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

const (
	drawWidth = 100 // the width of a drawing that has no terminal
	minBar    = 16
	maxBar    = 60
)

// timelineRun is one run as ci graph shows it.
type timelineRun struct {
	ID       int64
	Workflow string
	Status   string
	Ref      string
	Title    string
	Started  time.Time
	Stopped  time.Time
	Jobs     []timelineJob
	Notes    []string // what was not read, so that a drawing never hides a gap
}

// timelineJob is one job of a timelineRun.
type timelineJob struct {
	ID      int64
	Name    string
	Status  string
	Needs   []int64
	Wrapper bool
	Started time.Time
	Stopped time.Time // zero while the job runs
}

// ciGraph prints the graph of one run, or of the newest run of each workflow of a branch.
func ciGraph(ctx context.Context, c forge.Client, env Env, o opts, runIndex int64) int {
	if _, ok := c.(forge.RunDescriber); !ok {
		return cannotDraw(env)
	}
	var ids []int64
	if runIndex != 0 {
		id, err := resolveRun(ctx, c, runIndex)
		if err != nil {
			return fail(env, err)
		}
		ids = []int64{id}
	} else {
		var code int
		if ids, code = branchRuns(ctx, c, env, o.flags["branch"]); code != ExitOK {
			return code
		}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	width := 0
	if env.Width != nil {
		width = env.Width()
	}
	// The same callers as ci jobs get a drawing: a person at a terminal. --draw wins.
	drawing := o.flags["draw"] == "true" || (width > 0 && !env.IsAgent(o.caller))
	colour := width > 0 && env.Getenv("NO_COLOR") == "" && env.Getenv("TERM") != "dumb"
	if width > 0 || env.Getenv("COLUMNS") != "" {
		width = termWidth(env)
	} else {
		width = drawWidth
	}
	for i, id := range ids {
		jobs, err := c.CIJobs(ctx, id)
		if err != nil {
			return fail(env, err)
		}
		r := readRun(ctx, c, id, jobs, now())
		if errors.Is(r.failed, forge.ErrUnsupported) {
			return cannotDraw(env)
		}
		if r.failed != nil && r.detail.Status == "" {
			return fail(env, r.failed)
		}
		g := timeline(id, r)
		if !drawing {
			graphRows(env, g)
		} else {
			if i > 0 {
				fprintln(env.Stdout)
			}
			fprint(env.Stdout, drawTimeline(g, width, colour, now()))
		}
		for _, n := range g.Notes {
			fprintf(env.Stderr, "vcs: %s\n", clean(n))
		}
	}
	return ExitOK
}

func cannotDraw(env Env) int {
	fprintln(env.Stderr, "vcs: this forge cannot draw the jobs of a run")
	return ExitUnavailable
}

// branchRuns finds the newest run of each workflow on the head of a branch. No name means the
// branch that the checkout holds, and #<n> means the head of a pull request.
func branchRuns(ctx context.Context, c forge.Client, env Env, branch string) ([]int64, int) {
	if branch == "" {
		branch = "HEAD"
		if env.Exec != nil {
			if out, code := gitOut(ctx, env, "rev-parse", "--abbrev-ref", "HEAD"); code == 0 {
				branch = strings.TrimSpace(out)
			}
		}
	}
	var sha string
	if number, ok := strings.CutPrefix(branch, "#"); ok {
		n, err := strconv.Atoi(number)
		if err != nil || n < 1 {
			fprintf(env.Stderr, "vcs: %q is not a pull request number\n", branch)
			return nil, ExitUsage
		}
		pr, err := c.PRStatus(ctx, n)
		if err != nil {
			return nil, fail(env, err)
		}
		sha = pr.HeadSHA
	} else if sha, ok = commitOf(ctx, env, branch); !ok {
		fprintf(env.Stderr, "vcs: no commit for %q. Give a branch, #<n>, or a run id\n", branch)
		return nil, ExitFail
	}
	runs, err := c.CIRuns(ctx, forge.RunFilter{SHA: sha})
	if err != nil {
		return nil, fail(env, err)
	}
	newest := map[string]int64{}
	for _, r := range runs {
		newest[r.Workflow] = max(newest[r.Workflow], r.ID)
	}
	if len(newest) == 0 {
		fprintf(env.Stderr, "vcs: no run for %s at %.7s\n", clean(branch), sha)
		return nil, ExitFail
	}
	var ids []int64
	for _, workflow := range slices.Sorted(maps.Keys(newest)) {
		ids = append(ids, newest[workflow])
	}
	return ids, ExitOK
}

// timeline turns a read run into the jobs of a timeline. A wrapper stands for the jobs that it
// calls, so a need on it becomes a need on those, and they take its needs.
func timeline(id int64, r runRead) timelineRun {
	d := r.detail
	g := timelineRun{ID: id, Workflow: path.Base(d.Workflow), Status: d.Status, Ref: d.Ref, Title: d.Title, Started: d.Started, Stopped: d.Stopped}
	called := map[int64][]int{} // wrapper id -> indexes of the jobs that it calls
	for _, w := range r.nodes {
		if !w.NoLog {
			continue
		}
		for i, j := range r.nodes {
			rest, ok := strings.CutPrefix(j.Name, w.Name+"-")
			if _, err := strconv.Atoi(rest); (ok && err == nil) || strings.HasPrefix(j.Name, w.Name+" / ") {
				called[w.ID] = append(called[w.ID], i)
			}
		}
	}
	inherited := map[int][]int{}
	for i, w := range r.nodes {
		for _, c := range called[w.ID] {
			if len(r.nodes[c].Needs) == 0 {
				inherited[c] = r.nodes[i].Needs
			}
		}
	}
	untimed := 0
	for i, n := range r.nodes {
		j := timelineJob{ID: n.ID, Name: n.Name, Status: n.Status, Wrapper: n.NoLog}
		needs := n.Needs
		if more, ok := inherited[i]; ok {
			needs = more
		}
		var add func(int, int)
		add = func(at, deep int) {
			if inner := called[r.nodes[at].ID]; len(inner) > 0 && deep < len(r.nodes) {
				for _, c := range inner {
					add(c, deep+1)
				}
			} else if need := r.nodes[at].ID; need != n.ID && !slices.Contains(j.Needs, need) {
				j.Needs = append(j.Needs, need)
			}
		}
		for _, at := range needs {
			add(at, 0)
		}
		if t, ok := r.times[n.ID]; ok {
			j.Started, j.Stopped = t.Started, t.Stopped
			// The server can touch an old task again. A job never ends after its run.
			if !g.Stopped.IsZero() && j.Stopped.After(g.Stopped) {
				j.Stopped = g.Stopped
			}
		} else if !n.NoLog && (n.Status == "success" || red(n.Status)) {
			untimed++
		}
		g.Jobs = append(g.Jobs, j)
	}
	if !r.linked {
		g.Notes = append(g.Notes, "the workflow file was not read, so the needs are missing")
	}
	switch {
	case r.failed != nil:
		g.Notes = append(g.Notes, "the times were not read: "+r.failed.Error())
	case untimed > 0:
		g.Notes = append(g.Notes, fmt.Sprintf("no times for %d finished jobs, which are older than the tasks that vcs reads", untimed))
	}
	return g
}

// graphRows prints one row for each job, for a script.
func graphRows(env Env, g timelineRun) {
	start, _ := graphSpan(g, time.Time{})
	for _, j := range g.Jobs {
		from, long := "", ""
		if !j.Started.IsZero() {
			from = seconds(j.Started.Sub(start))
			if !j.Stopped.IsZero() {
				long = seconds(j.Stopped.Sub(j.Started))
			}
		}
		needs := make([]string, len(j.Needs))
		for i, n := range j.Needs {
			needs[i] = strconv.FormatInt(n, 10)
		}
		row(env, strconv.FormatInt(j.ID, 10), j.Name, j.Status, from, long, strings.Join(needs, ","), strconv.FormatInt(g.ID, 10))
	}
}

func seconds(d time.Duration) string { return strconv.FormatInt(int64(max(d, 0)/time.Second), 10) }

// graphSpan is the time from the first start to the last end. A job that runs ends now.
func graphSpan(g timelineRun, now time.Time) (start, end time.Time) {
	start, end = g.Started, g.Stopped
	for _, j := range g.Jobs {
		if j.Started.IsZero() {
			continue
		}
		if start.IsZero() || j.Started.Before(start) {
			start = j.Started
		}
		if j.Stopped.After(end) {
			end = j.Stopped
		}
	}
	if !finished(g.Status) && !start.IsZero() && now.After(end) {
		end = now
	}
	return start, end
}

// node is one drawn job.
type node struct {
	job      timelineJob
	from, to time.Duration // from the start of the run
	timed    bool
	parent   *node
	children []*node
	longest  bool
}

// drawTimeline renders a run as a tree. Each job is under the job that it waited for last.
func drawTimeline(g timelineRun, width int, colour bool, now time.Time) string {
	start, end := graphSpan(g, now)
	span := max(end.Sub(start), time.Second)
	tint := func(code, s string) string { return paint(colour && s != "", code, s) }

	nodes := map[int64]*node{}
	var order []*node
	var skipped, failed []string
	for _, j := range g.Jobs {
		if j.Status == "skipped" {
			skipped = append(skipped, clean(j.Name))
			continue
		}
		if j.Wrapper {
			continue
		}
		n := &node{job: j}
		if !j.Started.IsZero() {
			stop := j.Stopped
			if stop.IsZero() {
				stop = end
			}
			n.timed, n.from, n.to = true, max(j.Started.Sub(start), 0), max(stop.Sub(start), 0)
		}
		nodes[j.ID] = n
		order = append(order, n)
		if red(j.Status) {
			failed = append(failed, fmt.Sprintf("%s %s: vcs ci log %d --tail 80", tint("31", "✗"), clean(j.Name), j.ID))
		}
	}
	var roots []*node
	for _, n := range order {
		for _, id := range n.job.Needs {
			p := nodes[id]
			// The job that ended last is the one that held this job back.
			if p != nil && !descends(p, n) && (n.parent == nil || p.to >= n.parent.to) {
				n.parent = p
			}
		}
		if n.parent == nil {
			roots = append(roots, n)
		}
	}
	for _, n := range order {
		if n.parent != nil {
			n.parent.children = append(n.parent.children, n)
		}
	}
	var last *node
	for _, n := range order {
		if n.timed && (last == nil || n.to > last.to) {
			last = n
		}
	}
	for ; last != nil; last = last.parent {
		last.longest = true
	}

	type line struct {
		tree string
		n    *node
	}
	var lines []line
	byStart := func(a, b *node) int {
		if a.timed != b.timed {
			if a.timed {
				return -1
			}
			return 1
		}
		if a.from != b.from {
			return int(a.from - b.from)
		}
		return int(a.job.ID - b.job.ID)
	}
	var walk func(n *node, lead, branch, below string)
	walk = func(n *node, lead, branch, below string) {
		lines = append(lines, line{lead + branch, n})
		slices.SortFunc(n.children, byStart)
		for i, k := range n.children {
			if i == len(n.children)-1 {
				walk(k, lead+below, "└─", "  ")
			} else {
				walk(k, lead+below, "├─", "│ ")
			}
		}
	}
	slices.SortFunc(roots, byStart)
	for _, r := range roots {
		walk(r, "", "", "")
	}

	label := len("JOB")
	for _, l := range lines {
		label = max(label, utf8.RuneCountInString(l.tree)+2+utf8.RuneCountInString(clean(l.n.job.Name)))
	}
	// A narrow terminal cuts long names, and keeps room for the bars.
	const timeCol = 7
	label = min(label, max(width-timeCol-4-minBar, 20))
	bar := min(max(width-label-timeCol-4, minBar), maxBar)
	col := func(d time.Duration) int { return int(int64(d) * int64(bar) / int64(span)) }

	var b strings.Builder
	ref := g.Ref
	if fullSHA.MatchString(ref) {
		ref = ref[:7]
	}
	head := []string{g.Workflow, "run " + strconv.FormatInt(g.ID, 10), ref, g.Title}
	fprintln(&b, cut(clean(strings.Join(head, "  ")), width))
	jobs := "jobs"
	if len(order) == 1 {
		jobs = "job"
	}
	fprintf(&b, "%s %s  wall %s  %d %s, %d skipped\n\n", tint(tone(g.Status), glyph(g.Status)), clean(g.Status), short(end.Sub(start)), len(order), jobs, len(skipped))
	fprintf(&b, "%s  %*s  %s\n", pad("JOB", label), timeCol, "TIME", axis(span, bar))
	for _, l := range lines {
		n := l.n
		name := cut(l.tree+glyph(n.job.Status)+" "+clean(n.job.Name), label)
		shown := strings.Replace(pad(name, label), glyph(n.job.Status), tint(tone(n.job.Status), glyph(n.job.Status)), 1)
		took, graph := "-", ""
		if n.timed {
			took = short(n.to - n.from)
			a := min(col(n.from), bar-1)
			z := min(max(col(n.to), a+1), bar)
			q := a
			if n.parent != nil && n.parent.timed {
				q = min(col(n.parent.to), a)
			}
			mark := "▒"
			if n.longest {
				mark = "█"
			}
			graph = strings.Repeat(" ", q) + tint("2", strings.Repeat("·", a-q)) + tint(tone(n.job.Status), strings.Repeat(mark, z-a))
		}
		fprintln(&b, strings.TrimRight(fmt.Sprintf("%s  %*s  %s", shown, timeCol, took, graph), " "))
	}
	fprintln(&b)
	if len(skipped) > 0 {
		fprintln(&b, wrap("⊘ skipped:", group(skipped), width))
	}
	for _, r := range failed {
		fprintln(&b, r)
	}
	fprintln(&b, "█ longest chain   ▒ other jobs   · waiting")
	return b.String()
}

// descends reports that n is p or an ancestor of p, so that p cannot be the parent of n.
func descends(p, n *node) bool {
	for ; p != nil; p = p.parent {
		if p == n {
			return true
		}
	}
	return false
}

// group folds three or more names that start with the same two words into one entry.
func group(names []string) []string {
	stem := func(s string) string {
		f := strings.Fields(s)
		return strings.Join(f[:min(len(f), 2)], " ")
	}
	sets := map[string][]string{}
	for _, n := range names {
		sets[stem(n)] = append(sets[stem(n)], n)
	}
	var out []string
	for _, n := range names {
		set := sets[stem(n)]
		switch {
		case len(set) < 3:
			out = append(out, n)
		case set[0] == n:
			head, tail := []rune(n), []rune(n)
			for _, other := range set[1:] {
				o := []rune(other)
				i := 0
				for i < len(head) && i < len(o) && head[i] == o[i] {
					i++
				}
				head = head[:i]
				k := 0
				for k < len(tail) && k < len(o) && tail[len(tail)-1-k] == o[len(o)-1-k] {
					k++
				}
				tail = tail[len(tail)-k:]
			}
			out = append(out, fmt.Sprintf("%d × '%s…%s'", len(set), string(head), string(tail)))
		}
	}
	return out
}

// wrap lists items after a lead, and starts a new indented line before one passes the width.
func wrap(lead string, items []string, width int) string {
	lines, line := []string{}, lead
	for i, item := range items {
		if i < len(items)-1 {
			item += ","
		}
		if line != lead && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(item) > width {
			lines, line = append(lines, line), " "
		}
		line += " " + item
	}
	return strings.Join(append(lines, line), "\n")
}

// axis labels the time columns with about four round steps.
func axis(span time.Duration, bar int) string {
	steps := []time.Duration{time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 6 * time.Hour, 24 * time.Hour}
	step := steps[len(steps)-1]
	for _, s := range steps {
		if span/s <= 4 {
			step = s
			break
		}
	}
	line := []rune(strings.Repeat(" ", bar+8))
	for at := time.Duration(0); at <= span; at += step {
		text := "0"
		switch {
		case at == 0:
		case at%time.Hour == 0:
			text = fmt.Sprintf("%dh", at/time.Hour)
		case at%time.Minute == 0:
			text = fmt.Sprintf("%dm", at/time.Minute)
		default:
			text = short(at)
		}
		c := int(int64(at) * int64(bar) / int64(span))
		copy(line[c:], []rune(text))
	}
	return strings.TrimRight(string(line), " ")
}

// short writes a duration as 9s, 3m12s, or 1h04m.
func short(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	}
	return fmt.Sprintf("%ds", max(s, 0))
}

// The sign and the colour of a state are those of the job graph.
func glyph(status string) string {
	mark, _ := statusMark(status)
	return mark
}

func tone(status string) string {
	_, code := statusMark(status)
	return code
}

// clean drops control characters, so that a job name cannot drive the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:max(n-1, 0)]) + "…"
}

func pad(s string, n int) string { return s + strings.Repeat(" ", max(n-utf8.RuneCountInString(s), 0)) }
