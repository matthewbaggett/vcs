package forge

import (
	"context"
	"errors"
)

// WorkflowDispatcher starts one run of a workflow that has a workflow_dispatch trigger.
type WorkflowDispatcher interface {
	WorkflowDispatch(ctx context.Context, file, ref string) error
}

// Dispatch is one request to start a workflow run.
type Dispatch struct {
	File   string
	Ref    string
	Inputs map[string]string
}

// ErrNoDispatchRoute means the server has no workflow dispatch route. The workflow file exists.
var ErrNoDispatchRoute = errors.New("the server has no workflow dispatch route")

// WorkflowRunner starts a workflow run with inputs and reads a workflow file from a ref.
type WorkflowRunner interface {
	// WorkflowDispatchRun starts the run. It returns the run address, or "" when the server gives none.
	WorkflowDispatchRun(ctx context.Context, d Dispatch) (string, error)
	// WorkflowFile reads the text of a workflow file at a ref. A missing file gives ErrNotFound.
	WorkflowFile(ctx context.Context, file, ref string) ([]byte, error)
}
