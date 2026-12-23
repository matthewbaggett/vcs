package forgejo

// The job graph of one run. Three reads give it. The jobs of the run name what each job needs,
// as job keys. The workflow file of the commit turns a key into a job name. The task list of the
// repository holds the start and the end of each job.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// maxTaskPages bounds the search for the tasks of an old run.
const maxTaskPages = 40

type graphRunJSON struct {
	ID       int64     `json:"id"`
	Status   string    `json:"status"`
	Ref      string    `json:"prettyref"`
	SHA      string    `json:"commit_sha"`
	Title    string    `json:"title"`
	Workflow string    `json:"workflow_id"`
	Started  time.Time `json:"started"`
	Stopped  time.Time `json:"stopped"`
}

type graphJobJSON struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Status string   `json:"status"`
	RunsOn []string `json:"runs_on"`
	Needs  []string `json:"needs"`
	TaskID int64    `json:"task_id"`
}

type taskJSON struct {
	ID      int64     `json:"id"`
	Status  string    `json:"status"`
	Started time.Time `json:"run_started_at"`
	Updated time.Time `json:"updated_at"`
}

// CIRunGraph reads one run with its job graph.
func (c *Client) CIRunGraph(ctx context.Context, runID int64) (forge.RunGraph, error) {
	var g forge.RunGraph
	body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d", c.cfg.Repo, runID))
	if err != nil {
		return g, err
	}
	var run graphRunJSON
	if err := json.Unmarshal(body, &run); err != nil {
		return g, fmt.Errorf("the server did not return run %d", runID)
	}
	g = forge.RunGraph{ID: run.ID, Workflow: run.Workflow, Status: run.Status, Ref: run.Ref, Title: run.Title, Started: known(run.Started), Stopped: known(run.Stopped)}
	body, err = c.get(ctx, fmt.Sprintf("repos/%s/actions/runs/%d/jobs", c.cfg.Repo, runID))
	if err != nil {
		return g, err
	}
	var rows []graphJobJSON
	if err := json.Unmarshal(body, &rows); err != nil {
		var wrapped struct {
			Jobs []graphJobJSON `json:"workflow_jobs"`
		}
		if err2 := json.Unmarshal(body, &wrapped); err2 != nil || wrapped.Jobs == nil {
			return g, fmt.Errorf("the server did not return a job list for run %d", runID)
		}
		rows = wrapped.Jobs
	}
	slices.SortFunc(rows, func(a, b graphJobJSON) int { return int(a.ID - b.ID) })

	names, err := c.jobNames(ctx, run.Workflow, run.SHA)
	if err != nil {
		g.Notes = append(g.Notes, "the workflow file was not read, so some needs may be missing")
	}
	tasks, err := c.tasksOf(ctx, rows)
	if err != nil {
		g.Notes = append(g.Notes, "the task list was not read, so times are missing: "+err.Error())
	}
	unknown := 0
	for _, r := range rows {
		j := forge.GraphJob{ID: r.ID, Name: r.Name, Status: r.Status, Wrapper: len(r.RunsOn) == 0, Needs: resolveNeeds(rows, names, r)}
		if t, ok := tasks[r.TaskID]; ok {
			j.Started = known(t.Started)
			if t.Status != "running" && t.Status != "waiting" {
				j.Stopped = known(t.Updated)
				// The server can touch an old task again. A job never ends after its run.
				if !g.Stopped.IsZero() && j.Stopped.After(g.Stopped) {
					j.Stopped = g.Stopped
				}
			}
		} else if r.TaskID != 0 {
			unknown++
		}
		g.Jobs = append(g.Jobs, j)
	}
	if unknown > 0 && len(tasks) > 0 {
		g.Notes = append(g.Notes, fmt.Sprintf("no times for %d jobs, which are older than the tasks that vcs reads", unknown))
	}
	return g, nil
}

// known turns the "never" times of the server, the Unix epoch and year 1, into zero.
func known(t time.Time) time.Time {
	if t.Unix() <= 0 {
		return time.Time{}
	}
	return t
}

// tasksOf finds the task of each job. The list is newest first, so the search stops at the first
// page that reaches back past the oldest task of the run.
func (c *Client) tasksOf(ctx context.Context, jobs []graphJobJSON) (map[int64]taskJSON, error) {
	want := map[int64]bool{}
	oldest := int64(0)
	for _, j := range jobs {
		if j.TaskID == 0 {
			continue
		}
		want[j.TaskID] = true
		if oldest == 0 || j.TaskID < oldest {
			oldest = j.TaskID
		}
	}
	found := map[int64]taskJSON{}
	for page := 1; page <= maxTaskPages && len(found) < len(want); page++ {
		body, err := c.get(ctx, fmt.Sprintf("repos/%s/actions/tasks?page=%d&limit=50", c.cfg.Repo, page))
		if err != nil {
			return found, err
		}
		var out struct {
			Tasks []taskJSON `json:"workflow_runs"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return found, errors.New("the server did not return a task list")
		}
		if len(out.Tasks) == 0 {
			break
		}
		past := false
		for _, t := range out.Tasks {
			if want[t.ID] {
				found[t.ID] = t
			}
			past = past || t.ID <= oldest
		}
		if past {
			break
		}
	}
	return found, nil
}

// jobNames reads the workflow file of a commit and maps each job key to its job name.
func (c *Client) jobNames(ctx context.Context, workflow, sha string) (map[string]string, error) {
	if workflow == "" {
		return nil, errors.New("the run names no workflow")
	}
	var last error
	for _, dir := range []string{".forgejo", ".gitea", ".github"} {
		path := fmt.Sprintf("repos/%s/contents/%s/workflows/%s?ref=%s", c.cfg.Repo, dir, url.PathEscape(workflow), url.QueryEscape(sha))
		body, err := c.get(ctx, path)
		if err != nil {
			last = err
			continue
		}
		var file struct {
			Content string `json:"content"`
		}
		if err := json.Unmarshal(body, &file); err != nil {
			return nil, err
		}
		text, err := base64.StdEncoding.DecodeString(file.Content)
		if err != nil {
			return nil, err
		}
		var doc struct {
			Jobs map[string]struct {
				Name string `yaml:"name"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(text, &doc); err != nil {
			return nil, err
		}
		names := map[string]string{}
		for key, j := range doc.Jobs {
			names[key] = j.Name
			if j.Name == "" {
				names[key] = key
			}
		}
		return names, nil
	}
	return nil, last
}

// resolveNeeds turns the job keys that a job needs into job ids. A matrix job has one row for
// each leg. A wrapper stands for the jobs that it calls, so a need on it becomes a need on those.
func resolveNeeds(rows []graphJobJSON, names map[string]string, job graphJobJSON) []int64 {
	var ids []int64
	for _, key := range job.Needs {
		if strings.Contains(key, ".") { // a wrapper names the jobs that it calls
			continue
		}
		name := names[key]
		if name == "" {
			name = key
		}
		for _, r := range rows {
			if r.Name != name && !strings.HasPrefix(r.Name, name+" (") {
				continue
			}
			called := []int64{}
			if len(r.RunsOn) == 0 {
				for _, x := range rows {
					n, ok := strings.CutPrefix(x.Name, r.Name+"-")
					if _, err := strconv.Atoi(n); ok && err == nil {
						called = append(called, x.ID)
					}
				}
			}
			if len(called) == 0 {
				called = []int64{r.ID}
			}
			for _, id := range called {
				if id != job.ID && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}
