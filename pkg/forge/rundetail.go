package forge

import (
	"context"
	"time"
)

// RunDetail is one run: which workflow file made it, at which commit, and when. An unknown time
// is zero.
type RunDetail struct {
	Workflow string
	SHA      string
	Status   string
	Ref      string
	Title    string
	Started  time.Time
	Stopped  time.Time
}

// JobTime is when one job ran. Stopped is zero while the job runs.
type JobTime struct {
	Started time.Time
	Stopped time.Time
}

// Took is how long the job ran, or has run at the time now.
func (t JobTime) Took(now time.Time) time.Duration {
	end := t.Stopped
	if end.IsZero() {
		end = now
	}
	return max(end.Sub(t.Started), 0)
}

// RunDescriber is the optional interface of a driver that reads what a job graph needs.
type RunDescriber interface {
	RunDetail(ctx context.Context, runID int64) (RunDetail, error)
	// JobTimes returns when each job of a run ran, by job id. A job with no known time has no
	// entry.
	JobTimes(ctx context.Context, runID int64) (map[int64]JobTime, error)
}
