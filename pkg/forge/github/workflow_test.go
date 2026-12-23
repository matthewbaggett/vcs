package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

const slicesYML = "on:\n  workflow_dispatch:\n    inputs:\n      slice: {}\n"

// dispatchServer answers the contents and dispatch routes. The status sets the dispatch answer.
func dispatchServer(t *testing.T, status int, answer string, token string) (*Client, *[]call) {
	t.Helper()
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		c := call{Method: req.Method, Path: req.URL.EscapedPath(), Query: req.URL.RawQuery}
		_ = json.Unmarshal(raw, &c.Body)
		calls = append(calls, c)
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/repos/o/r/contents/.github/workflows/slices.yml":
			enc := base64.StdEncoding.EncodeToString([]byte(slicesYML))
			_, _ = w.Write([]byte(`{"type":"file","encoding":"base64","content":"` + enc[:10] + `\n` + enc[10:] + `"}`))
		case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/dispatches"):
			w.WriteHeader(status)
			_, _ = w.Write([]byte(answer))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, Repo: "o/r", Token: token}), &calls
}

func TestWorkflowFile(t *testing.T) {
	c, calls := dispatchServer(t, http.StatusNoContent, "", "s3cr3t-tok")
	text, err := c.WorkflowFile(context.Background(), "slices.yml", "feature/x")
	if err != nil || string(text) != slicesYML {
		t.Fatalf("text = %q, %v", text, err)
	}
	if q := (*calls)[0].Query; q != "ref=feature%2Fx" {
		t.Errorf("query = %q", q)
	}
	if _, err := c.WorkflowFile(context.Background(), "gone.yml", "main"); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("missing file: err = %v", err)
	}
	// The driver takes a path with a folder as it is.
	text, err = c.WorkflowFile(context.Background(), ".github/workflows/slices.yml", "main")
	if err != nil || string(text) != slicesYML {
		t.Errorf("full path: text = %q, %v", text, err)
	}
}

func TestWorkflowDispatchRun(t *testing.T) {
	c, calls := dispatchServer(t, http.StatusNoContent, "", "s3cr3t-tok")
	u, err := c.WorkflowDispatchRun(context.Background(), forge.Dispatch{File: "slices.yml", Ref: "feature/x", Inputs: map[string]string{"slice": "all"}})
	if err != nil || u != "" {
		t.Fatalf("url = %q, %v", u, err)
	}
	got := (*calls)[0]
	if got.Method != http.MethodPost || got.Path != "/repos/o/r/actions/workflows/slices.yml/dispatches" {
		t.Errorf("call = %+v", got)
	}
	in, _ := got.Body["inputs"].(map[string]any)
	if got.Body["ref"] != "feature/x" || in["slice"] != "all" {
		t.Errorf("body = %+v", got.Body)
	}
	// A full path dispatches by the file name.
	if err := c.WorkflowDispatch(context.Background(), ".github/workflows/slices.yml", "main"); err != nil {
		t.Fatal(err)
	}
	if p := (*calls)[1].Path; p != "/repos/o/r/actions/workflows/slices.yml/dispatches" {
		t.Errorf("path = %q", p)
	}
	if _, ok := (*calls)[1].Body["inputs"]; ok {
		t.Errorf("no inputs were given, but the body has them: %+v", (*calls)[1].Body)
	}
}

func TestWorkflowDispatchRunURL(t *testing.T) {
	c, _ := dispatchServer(t, http.StatusOK, `{"workflow_run_id":5,"run_url":"https://api.github.com/repos/o/r/actions/runs/5","html_url":"https://github.com/o/r/actions/runs/5"}`, "s3cr3t-tok")
	u, err := c.WorkflowDispatchRun(context.Background(), forge.Dispatch{File: "slices.yml", Ref: "main"})
	if err != nil || u != "https://github.com/o/r/actions/runs/5" {
		t.Fatalf("url = %q, %v", u, err)
	}
}

func TestWorkflowDispatchRunErrors(t *testing.T) {
	ctx := context.Background()
	// The workflow is missing.
	c, _ := dispatchServer(t, http.StatusNotFound, `{"message":"Not Found"}`, "s3cr3t-tok")
	if _, err := c.WorkflowDispatchRun(ctx, forge.Dispatch{File: "gone.yml", Ref: "main"}); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("missing workflow: err = %v", err)
	}
	// The workflow exists, so the 404 is the token.
	_, err := c.WorkflowDispatchRun(ctx, forge.Dispatch{File: "slices.yml", Ref: "main"})
	if err == nil || errors.Is(err, forge.ErrNotFound) || !strings.Contains(err.Error(), "actions write") || strings.Contains(err.Error(), "s3cr3t") {
		t.Errorf("token 404: err = %v", err)
	}
	c, _ = dispatchServer(t, http.StatusNotFound, `{"message":"Not Found"}`, "")
	if _, err := c.WorkflowDispatchRun(ctx, forge.Dispatch{File: "slices.yml", Ref: "main"}); err == nil || !strings.Contains(err.Error(), "vcs auth setup") {
		t.Errorf("no token: err = %v", err)
	}
	// GitHub refuses a workflow with no workflow_dispatch trigger with 422.
	c, _ = dispatchServer(t, http.StatusUnprocessableEntity, `{"message":"Workflow does not have 'workflow_dispatch' trigger"}`, "s3cr3t-tok")
	_, err = c.WorkflowDispatchRun(ctx, forge.Dispatch{File: "slices.yml", Ref: "main"})
	var fe *forge.Error
	if !errors.As(err, &fe) || fe.Status != http.StatusUnprocessableEntity {
		t.Errorf("422: err = %v", err)
	}
}
