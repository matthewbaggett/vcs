package forge

import (
	"context"
	"time"
)

// RunGrapher is the optional interface of a driver that reads the job graph of one run.
// The command asserts it, so a driver without it needs no stub.
type RunGrapher interface {
	CIRunGraph(ctx context.Context, runID int64) (RunGraph, error)
}

// RunGraph is one CI run, its jobs, and what each job waits for. An unknown time is zero.
type RunGraph struct {
	ID       int64
	Workflow string
	Status   string
	Ref      string
	Title    string
	Started  time.Time
	Stopped  time.Time
	Jobs     []GraphJob
	// Notes say what the driver could not read, so that a graph never hides a gap.
	Notes []string
}

// GraphJob is one job of a RunGraph.
type GraphJob struct {
	ID      int64
	Name    string
	Status  string
	Needs   []int64 // ids of the jobs of this run that it waits for
	Wrapper bool    // a job that only calls a reusable workflow
	Started time.Time
	Stopped time.Time // zero while the job runs
}
