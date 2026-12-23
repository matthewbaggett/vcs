package forge

import (
	"context"
	"time"
)

// RunDetail says which workflow file made a run, and at which commit.
type RunDetail struct {
	Workflow string
	SHA      string
}

// RunDescriber is the optional interface of a driver that reads what a job graph needs.
type RunDescriber interface {
	RunDetail(ctx context.Context, runID int64) (RunDetail, error)
	// JobTimes returns how long each job of a run took, by job id. A job with no known time
	// has no entry.
	JobTimes(ctx context.Context, runID int64) (map[int64]time.Duration, error)
}
