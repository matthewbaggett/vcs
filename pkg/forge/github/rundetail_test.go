package github

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestRunDetailStates(t *testing.T) {
	for body, want := range map[string]string{
		`{"status":"completed","conclusion":"failure","updated_at":"2026-01-01T00:01:00Z","run_started_at":"2026-01-01T00:00:00Z"}`: "failure",
		`{"status":"in_progress","run_started_at":"2026-01-01T00:00:00Z"}`:                                                          "running",
		`{"status":"queued"}`: "queued",
	} {
		c := newServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
		d, err := c.RunDetail(context.Background(), 1)
		if err != nil || d.Status != want || d.Stopped.IsZero() != (want != "failure") {
			t.Errorf("%s: %+v, %v", want, d, err)
		}
	}
}

func TestJobTimesRunning(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/jobs") {
			_, _ = w.Write([]byte(`{"jobs":[{"id":1,"started_at":"2026-01-01T00:00:00Z"},{"id":2}]}`))
		}
	})
	times, err := c.JobTimes(context.Background(), 1)
	if err != nil || len(times) != 1 || !times[1].Stopped.IsZero() {
		t.Errorf("%+v, %v", times, err)
	}
}
