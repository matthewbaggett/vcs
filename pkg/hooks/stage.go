package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The states of one step.
const (
	StepOK        = "ok"
	StepSkipped   = "skipped"
	StepFailed    = "failed"
	StepNotRun    = "not run"
	fixContainer  = "make up"
	fixTool       = "mise install"
	statusPassed  = "passed"
	statusFailed  = "failed"
	statusSkipped = "skipped"
)

// Step is the result of one step of a run.
type Step struct {
	Name  string `json:"name"`
	State string `json:"state"`
	MS    int    `json:"duration_ms"`
	// Output holds what a step printed when it did not pass.
	Output string `json:"output,omitempty"`
	// Fix is the command that makes a step able to run.
	Fix string `json:"fix,omitempty"`
}

// Report is the result of one stage.
type Report struct {
	Hook  string `json:"hook"`
	Scope string `json:"scope"`
	Steps []Step `json:"steps"`
}

// Count returns the number of steps in a state.
func (r Report) Count(state string) int {
	n := 0
	for _, s := range r.Steps {
		if s.State == state {
			n++
		}
	}
	return n
}

var (
	missingTool = regexp.MustCompile(`(?m)command not found|^\S*sh: (line )?(\d+: )?\S+: not found$|executable file not found`)
	noContainer = regexp.MustCompile(`service "[^"]+" is not running|Cannot connect to the Docker daemon|Error response from daemon: (No such container|[Cc]ontainer \S+ is not running)`)
)

// StageRequest names one run.
type StageRequest struct {
	Root  string
	Stage string
	// MessageFile is the commit message file of the commit-msg stage.
	MessageFile string
	// All widens the run to the whole tree.
	All bool
}

// RunStage runs one stage with hk. It runs the check command of each step, never the fix
// command. An error wraps ErrNotRun when no step could run.
func RunStage(ctx context.Context, req StageRequest) (Report, error) {
	rep := Report{Hook: req.Stage, Steps: []Step{}}
	if _, err := os.Stat(filepath.Join(req.Root, "hk.pkl")); err != nil {
		return rep, fmt.Errorf("%w: no hk.pkl in %s", ErrNotRun, req.Root)
	}
	hk, ok := findHK(ctx, req.Root)
	if !ok {
		return rep, fmt.Errorf("%w: hk is not installed. Run: %s", ErrNotRun, fixTool)
	}

	scope := ResolveScope(ctx, req.Root, req.Stage)
	if req.All {
		scope = tree("asked for")
	}
	rep.Scope = scope.Reason

	args := []string{"run", req.Stage}
	if req.MessageFile != "" {
		args = append(args, req.MessageFile)
	}
	args = append(args, "--check", "--no-fail-fast", "--format", "json")
	args = append(args, scope.Args()...)
	out, errs, runErr := runEnv(ctx, req.Root, append(scope.Env(), miseTools(ctx, req.Root)...), hk, args...)

	var res struct {
		Status  string `json:"status"`
		Failure string `json:"failure"`
		Steps   []struct {
			Name     string `json:"name"`
			Status   string `json:"status"`
			Duration int    `json:"duration_ms"`
			Output   string `json:"output"`
		} `json:"steps"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		if runErr == nil {
			runErr = err
		}
		return rep, fmt.Errorf("%w: hk run %s failed: %s", ErrNotRun, req.Stage, reason(errs, runErr))
	}
	for _, s := range res.Steps {
		step := Step{Name: s.Name, MS: s.Duration}
		switch s.Status {
		case statusPassed:
			step.State = StepOK
		case statusSkipped:
			step.State = StepSkipped
		case statusFailed:
			step.State, step.Output = StepFailed, s.Output
			switch {
			case noContainer.MatchString(s.Output):
				step.State, step.Fix = StepNotRun, fixContainer
			case missingTool.MatchString(s.Output):
				step.State, step.Fix = StepNotRun, fixTool
			}
		default:
			// hk cancels the other steps after a failure. An unknown state is not a pass.
			step.State = StepNotRun
		}
		rep.Steps = append(rep.Steps, step)
	}
	// A failed run with no failed step did not run its checks.
	if (res.Status == statusFailed || runErr != nil) && rep.Count(StepFailed) == 0 && rep.Count(StepNotRun) == 0 {
		why := res.Failure
		if why == "" {
			why = reason(errs, errors.New("hk gave no reason"))
		}
		return rep, fmt.Errorf("%w: hk run %s failed: %s", ErrNotRun, req.Stage, strings.Join(strings.Fields(why), " "))
	}
	return rep, nil
}

// miseTools puts the programs that mise pins for the project first on PATH, so a step finds them.
// The `mise bin-paths` command lists installed tools only. It never installs one.
func miseTools(ctx context.Context, root string) []string {
	out, _, err := run(ctx, root, "mise", "bin-paths")
	dirs := strings.Fields(out)
	if err != nil || len(dirs) == 0 {
		return nil
	}
	dirs = append(dirs, os.Getenv("PATH"))
	return []string{"PATH=" + strings.Join(dirs, string(os.PathListSeparator))}
}
