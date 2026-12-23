package cli

// The job graph of a run, drawn for a person at a terminal.

import (
	"context"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// graphJob is one node: a job, the nodes that it waits on, and its time.
type graphJob struct {
	forge.Job
	Needs []int // indexes into the same slice
	Took  time.Duration
}

// wantGraph says whether to draw. The flags win. Without one, only a person at a terminal
// gets a graph, so that pipes, scripts, and agents keep the plain rows.
func wantGraph(env Env, o opts) bool {
	switch {
	case o.flags["no-graph"] == "true":
		return false
	case o.flags["graph"] == "true":
		return true
	}
	return env.IsTerminal && !env.IsAgent(o.caller)
}

type workflowJob struct {
	Name  string    `yaml:"name"`
	Needs yaml.Node `yaml:"needs"`
}

// linkJobs matches each job to its entry in the workflow file, and records what it waits on.
// A matrix job is "name (values)", and a job of a reusable workflow is "caller / job".
func linkJobs(jobs []forge.Job, workflow []byte) ([]graphJob, bool) {
	out := make([]graphJob, len(jobs))
	for i, j := range jobs {
		out[i] = graphJob{Job: j}
	}
	var file struct {
		Jobs map[string]workflowJob `yaml:"jobs"`
	}
	if yaml.Unmarshal(workflow, &file) != nil || len(file.Jobs) == 0 {
		return out, false
	}
	names := map[string]string{} // shown name -> key
	for key, w := range file.Jobs {
		names[key] = key
		if w.Name != "" {
			names[w.Name] = key
		}
	}
	nodes := map[string][]int{} // key -> job indexes
	keys := make([]string, len(jobs))
	for i, j := range jobs {
		name := j.Name
		key, ok := names[name]
		if !ok {
			name, _, _ = strings.Cut(name, " / ")
			if key, ok = names[name]; !ok {
				name, _, _ = strings.Cut(name, " (")
				key, ok = names[name]
			}
		}
		if ok {
			keys[i] = key
			nodes[key] = append(nodes[key], i)
		}
	}
	for i, key := range keys {
		if key == "" {
			continue
		}
		needs := file.Jobs[key].Needs
		var list []string
		var one string
		if needs.Decode(&list) != nil && needs.Decode(&one) == nil {
			list = []string{one}
		}
		for _, n := range list {
			out[i].Needs = append(out[i].Needs, nodes[n]...)
		}
	}
	return out, true
}

// order puts each job after the jobs that it waits on. Jobs of one depth keep their order.
func order(jobs []graphJob) []int {
	depth := make([]int, len(jobs))
	// A pass for each job settles the longest chain. A loop in a bad file stops at the bound.
	for range jobs {
		for i, j := range jobs {
			for _, n := range j.Needs {
				depth[i] = max(depth[i], min(depth[n]+1, len(jobs)))
			}
		}
	}
	out := make([]int, len(jobs))
	for i := range out {
		out[i] = i
	}
	sort.SliceStable(out, func(a, b int) bool { return depth[out[a]] < depth[out[b]] })
	return out
}

// The bits of a connector cell, and the box character for each set of bits.
const (
	up = 1 << iota
	down
	left
	right
)

var box = [16]rune{' ', '╵', '╷', '│', '╴', '┘', '┐', '┤', '╶', '└', '┌', '├', '─', '┴', '┬', '┼'}

// lane is one vertical line: the job that it comes from, and the jobs still to reach.
type lane struct{ waiting map[int]bool }

// drawGraph returns the lines of the graph. Each job has one line. A line runs from each job
// down to every job that waits on it.
func drawGraph(jobs []graphJob, colour bool, width int) []string {
	seq := order(jobs)
	placed := map[int]bool{}
	children := map[int]map[int]bool{}
	for i, j := range jobs {
		for _, n := range j.Needs {
			if children[n] == nil {
				children[n] = map[int]bool{}
			}
			children[n][i] = true
		}
	}
	var lanes []*lane
	type line struct {
		graph []rune
		col   int // the column of the node, or none for a connector line
		job   int
	}
	var lines []line
	for _, i := range seq {
		var feeding []int
		before := make([]bool, len(lanes))
		for c, l := range lanes {
			before[c] = l != nil
			if l != nil && l.waiting[i] {
				feeding = append(feeding, c)
				delete(l.waiting, i)
				if len(l.waiting) == 0 {
					lanes[c] = nil
				}
			}
		}
		col := 0
		for col < len(lanes) && lanes[col] != nil {
			col++
		}
		if col == len(lanes) {
			lanes = append(lanes, nil)
		}
		if len(feeding) > 0 {
			lo, hi := col, col
			for _, c := range feeding {
				lo, hi = min(lo, c), max(hi, c)
			}
			row := make([]rune, 0, 2*len(lanes))
			for c := range lanes {
				bits := 0
				if c < len(before) && before[c] {
					bits |= up
				}
				if lanes[c] != nil || c == col {
					bits |= down
				}
				if c > lo && c <= hi {
					bits |= left
				}
				if c >= lo && c < hi {
					bits |= right
				}
				fill := ' '
				if bits&right != 0 {
					fill = '─'
				}
				row = append(row, box[bits], fill)
			}
			lines = append(lines, line{graph: row, col: -1})
		}
		row := make([]rune, 0, 2*len(lanes))
		for c := range lanes {
			r := ' '
			switch {
			case c == col:
				r = '●'
			case lanes[c] != nil:
				r = '│'
			}
			row = append(row, r, ' ')
		}
		lines = append(lines, line{graph: row, col: col, job: i})
		placed[i] = true
		waiting := map[int]bool{}
		for child := range children[i] {
			if !placed[child] {
				waiting[child] = true
			}
		}
		if len(waiting) > 0 {
			lanes[col] = &lane{waiting}
		}
	}
	graphWidth := 0
	for _, l := range lines {
		graphWidth = max(graphWidth, utf8.RuneCountInString(strings.TrimRight(string(l.graph), " ")))
	}
	var out []string
	for _, l := range lines {
		if l.col < 0 {
			out = append(out, strings.TrimRight(string(l.graph), " "))
			continue
		}
		j := jobs[l.job]
		mark, code := statusMark(j.Status)
		graph := []rune(strings.TrimRight(string(l.graph), " "))
		pad := strings.Repeat(" ", max(graphWidth-len(graph), 0))
		tail := "  " + j.Status
		if j.Took > 0 {
			tail += "  " + j.Took.Round(time.Second).String()
		}
		if red(j.Status) && !j.NoLog {
			tail += "  (vcs ci log " + strconv.FormatInt(j.ID, 10) + ")"
		}
		room := width - graphWidth - 3 - utf8.RuneCountInString(tail)
		name := []rune(field(j.Name))
		if width > 0 && len(name) > max(room, 8) {
			name = append(name[:max(room, 8)-1], '…')
		}
		// The node shows the state, so a run with no colour still reads.
		node := string(graph[:2*l.col]) + paint(colour, code, mark) + string(graph[2*l.col+1:])
		out = append(out, node+pad+" "+string(name)+paint(colour, code, tail))
	}
	return out
}

// statusMark gives the node sign and the colour code of a state.
func statusMark(status string) (string, string) {
	switch status {
	case "success", "neutral":
		return "✓", "32"
	case "failure", "error", "action_required":
		return "✗", "31"
	case "running", "in_progress":
		return "●", "33"
	case "cancelled", "skipped":
		return "⊘", "90"
	}
	return "○", "90"
}

func paint(colour bool, code, s string) string {
	if !colour {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// runRead is all that a drawing of one run needs.
type runRead struct {
	detail forge.RunDetail
	nodes  []graphJob
	linked bool // the workflow file gave the needs
	times  map[int64]forge.JobTime
	failed error // why the run or its times were not read
}

// readRun reads the names, the needs, and the times of the jobs of one run. It is the one reader
// of ci jobs and ci graph.
func readRun(ctx context.Context, c forge.Client, runID int64, jobs []forge.Job, now time.Time) runRead {
	r := runRead{}
	r.nodes, r.linked = linkJobs(jobs, nil)
	d, ok := c.(forge.RunDescriber)
	if !ok {
		return r
	}
	info, err := d.RunDetail(ctx, runID)
	if err != nil {
		r.failed = err
	} else {
		r.detail = info
		if wf, ok := c.(forge.WorkflowRunner); ok && info.Workflow != "" {
			if text, err := wf.WorkflowFile(ctx, path.Base(info.Workflow), info.SHA); err == nil {
				r.nodes, r.linked = linkJobs(jobs, text)
			}
		}
	}
	times, err := d.JobTimes(ctx, runID)
	if err != nil {
		r.failed = err
		return r
	}
	r.times = times
	for i := range r.nodes {
		if t, ok := times[r.nodes[i].ID]; ok {
			r.nodes[i].Took = t.Took(now)
		}
	}
	return r
}

// printGraph reads one run and draws it. With no workflow file the graph has no lines, and
// standard error says so. With no task list it has no times.
func printGraph(ctx context.Context, c forge.Client, env Env, runID int64, jobs []forge.Job) {
	r := readRun(ctx, c, runID, jobs, time.Now())
	if !r.linked {
		fprintf(env.Stderr, "vcs: cannot read the workflow file of run %d, so the graph has no lines\n", runID)
	}
	colour := env.IsTerminal && env.Getenv("NO_COLOR") == "" && env.Getenv("TERM") != "dumb"
	for _, l := range drawGraph(r.nodes, colour, termWidth(env)) {
		fprintln(env.Stdout, l)
	}
}

// termWidth is COLUMNS, else the width of the terminal, else 80.
func termWidth(env Env) int {
	if n, err := strconv.Atoi(env.Getenv("COLUMNS")); err == nil && n > 0 {
		return n
	}
	if env.Width != nil {
		if n := env.Width(); n > 0 {
			return n
		}
	}
	return 80
}
