package github

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// labelHost is a fake GitHub with two labels and one milestone, and keeps each write.
func labelHost(t *testing.T, writes *[]string) *Client {
	t.Helper()
	const goal = `{"number":3,"title":"v1","state":"open","open_issues":2,"closed_issues":1,"due_on":"2026-12-01T08:00:00Z","description":null}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			body, _ := io.ReadAll(req.Body)
			*writes = append(*writes, strings.TrimSpace(req.Method+" "+req.URL.EscapedPath()+" "+string(body)))
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		switch req.URL.Path {
		case "/repos/o/r/labels":
			_, _ = w.Write([]byte(`[{"id":1,"name":"Bug","color":"ff0000","description":"d"},{"id":2,"name":"to do","color":"00ff00"}]`))
		case "/repos/o/r/milestones":
			_, _ = w.Write([]byte("[" + goal + "]"))
		case "/repos/o/r/milestones/3":
			_, _ = w.Write([]byte(goal))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, Repo: "o/r", HTTP: srv.Client()})
}

func TestLabels(t *testing.T) {
	var writes []string
	c, ctx := labelHost(t, &writes), context.Background()
	got, err := c.LabelList(ctx)
	if err != nil || len(got) != 2 || got[0].ID != 1 || got[0].Color != "ff0000" || got[0].Description != "d" {
		t.Errorf("list: %v %v", got, err)
	}
	if err := c.LabelCreate(ctx, "new", "#0000ff", "x"); err != nil {
		t.Error(err)
	}
	if err := c.LabelRename(ctx, 2, "done"); err != nil {
		t.Error(err)
	}
	want := `POST /repos/o/r/labels {"color":"0000ff","description":"x","name":"new"}
PATCH /repos/o/r/labels/to%20do {"new_name":"done"}`
	if s := strings.Join(writes, "\n"); s != want {
		t.Errorf("\n%s", s)
	}
	if err := c.LabelRename(ctx, 9, "x"); err == nil {
		t.Error("an unknown id must fail")
	}
}

func TestMilestones(t *testing.T) {
	var writes []string
	c, ctx := labelHost(t, &writes), context.Background()
	list, err := c.MilestoneList(ctx, "all")
	if err != nil || len(list) != 1 || list[0].ID != 3 || list[0].Due != "2026-12-01" || list[0].Open != 2 || list[0].Closed != 1 {
		t.Errorf("list: %v %v", list, err)
	}
	for _, ref := range []string{"3", "v1"} {
		if m, err := c.MilestoneView(ctx, ref); err != nil || m.ID != 3 {
			t.Errorf("view %s: %v %v", ref, m, err)
		}
	}
	if _, err := c.MilestoneView(ctx, "v9"); err == nil {
		t.Error("an unknown title must fail")
	}
	if err := c.MilestoneCreate(ctx, "V1", "", ""); err == nil || len(writes) != 0 {
		t.Errorf("duplicate: %v %v", err, writes)
	}
	if err := c.MilestoneCreate(ctx, "v2", "2026-12-24", "d"); err != nil {
		t.Error(err)
	}
	if s := strings.Join(writes, "\n"); s != `POST /repos/o/r/milestones {"description":"d","due_on":"2026-12-24T12:00:00Z","title":"v2"}` {
		t.Errorf("\n%s", s)
	}
}
