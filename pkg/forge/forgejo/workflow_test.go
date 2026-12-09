package forgejo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestWorkflowDispatch(t *testing.T) {
	var method, path, body string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.WriteHeader(204)
	})
	if err := c.WorkflowDispatch(context.Background(), "nightly.yml", "main"); err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/api/v1/repos/o/r/actions/workflows/nightly.yml/dispatches" || body != `{"ref":"main"}` {
		t.Errorf("dispatch: %s %s %s", method, path, body)
	}
	bad := newServer(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 404) })
	if err := bad.WorkflowDispatch(context.Background(), "x.yml", "main"); err == nil {
		t.Errorf("a 404 gave no error")
	}
}

func TestWorkflowDispatchRunBody(t *testing.T) {
	cases := []struct {
		name    string
		d       forge.Dispatch
		reply   func(w http.ResponseWriter)
		body    string
		wantURL string
	}{
		{"ref only", forge.Dispatch{File: "deploy.yml", Ref: "main"}, func(w http.ResponseWriter) { w.WriteHeader(204) }, `{"ref":"main"}`, ""},
		{"inputs", forge.Dispatch{File: "deploy.yml", Ref: "release/1", Inputs: map[string]string{"env": "staging", "dry": "true"}}, func(w http.ResponseWriter) { w.WriteHeader(204) }, `{"inputs":{"dry":"true","env":"staging"},"ref":"release/1"}`, ""},
		{"run address", forge.Dispatch{File: "deploy.yml", Ref: "main"}, func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"html_url":"https://git.example/o/r/actions/runs/9"}`))
		}, `{"ref":"main"}`, "https://git.example/o/r/actions/runs/9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var method, path, body string
			c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				method, path = r.Method, r.URL.Path
				b, _ := io.ReadAll(r.Body)
				body = string(b)
				tc.reply(w)
			})
			got, err := c.WorkflowDispatchRun(context.Background(), tc.d)
			if err != nil {
				t.Fatal(err)
			}
			if method != "POST" || path != "/api/v1/repos/o/r/actions/workflows/deploy.yml/dispatches" || body != tc.body || got != tc.wantURL {
				t.Errorf("%s %s %s url=%q", method, path, body, got)
			}
		})
	}
}

func TestWorkflowDispatchRunMissingRoute(t *testing.T) {
	// The dispatch route answers 404, and the workflow file exists: the route is missing.
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/raw/.forgejo/workflows/deploy.yml") {
			_, _ = w.Write([]byte("on: workflow_dispatch\n"))
			return
		}
		http.Error(w, "not found", 404)
	})
	_, err := c.WorkflowDispatchRun(context.Background(), forge.Dispatch{File: "deploy.yml", Ref: "main"})
	if !errors.Is(err, forge.ErrNoDispatchRoute) || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing route: %v", err)
	}
	// Both calls answer 404: the workflow file is missing, not the route.
	gone := newServer(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 404) })
	_, err = gone.WorkflowDispatchRun(context.Background(), forge.Dispatch{File: "deploy.yml", Ref: "main"})
	if errors.Is(err, forge.ErrNoDispatchRoute) || !errors.Is(err, forge.ErrNotFound) || !strings.Contains(err.Error(), "is not in the repository") {
		t.Errorf("missing file: %v", err)
	}
}
