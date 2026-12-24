package forgejo

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestReleases(t *testing.T) {
	const one = `{"id":7,"tag_name":"v1","name":"One","body":"b","draft":true,"created_at":"c","html_url":"u","assets":[{"id":3,"name":"a.tgz","size":2,"browser_download_url":"d"}]}`
	var writes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "token tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case req.Method == http.MethodGet:
			// A server that caps a page at one row. The list ends at the empty page.
			switch req.URL.Query().Get("page") {
			case "1", "2":
				_, _ = w.Write([]byte("[" + one + "]"))
			default:
				_, _ = w.Write([]byte("[]"))
			}
		case strings.HasSuffix(req.URL.Path, "/assets"):
			f, h, err := req.FormFile("attachment")
			if err != nil {
				t.Error(err)
				return
			}
			b, _ := io.ReadAll(f)
			writes = append(writes, "upload "+req.URL.RawQuery+" "+h.Filename+" "+string(b))
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":4,"name":"a.tgz","browser_download_url":"d2"}`))
		default:
			body, _ := io.ReadAll(req.Body)
			writes = append(writes, strings.TrimSpace(req.Method+" "+req.URL.Path+" "+string(body)))
			_, _ = w.Write([]byte(one))
		}
	}))
	t.Cleanup(srv.Close)
	c, ctx := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok", HTTP: srv.Client()}), context.Background()

	all, err := c.ReleaseList(ctx, 0)
	if err != nil || len(all) != 2 || all[0].ID != 7 || !all[0].Draft || len(all[0].Assets) != 1 || all[0].Assets[0].Name != "a.tgz" {
		t.Fatalf("list: %+v %v", all, err)
	}
	if got, err := c.ReleaseList(ctx, 1); err != nil || len(got) != 1 {
		t.Errorf("limit: %d %v", len(got), err)
	}
	if r, err := c.ReleaseCreate(ctx, forge.NewRelease{Tag: "v2", Title: "Two", Target: "main", Draft: true}); err != nil || r.ID != 7 {
		t.Errorf("create: %+v %v", r, err)
	}
	title, body, target, no := "T", "B", "dev", false
	if _, err := c.ReleaseEdit(ctx, 7, forge.ReleaseEdit{Title: &title, Body: &body, Target: &target, Draft: &no, Prerelease: &no}); err != nil {
		t.Error(err)
	}
	if a, err := c.ReleaseAssetUpload(ctx, forge.Release{ID: 7}, "a.tgz", strings.NewReader("hi"), 2); err != nil || a.URL != "d2" {
		t.Errorf("upload: %+v %v", a, err)
	}
	if err := c.ReleaseAssetDelete(ctx, 7, 3); err != nil {
		t.Error(err)
	}
	if err := c.ReleaseDelete(ctx, 7); err != nil {
		t.Error(err)
	}
	want := `POST /api/v1/repos/o/r/releases {"body":"","draft":true,"name":"Two","prerelease":false,"tag_name":"v2","target_commitish":"main"}
PATCH /api/v1/repos/o/r/releases/7 {"body":"B","draft":false,"name":"T","prerelease":false,"target_commitish":"dev"}
upload name=a.tgz a.tgz hi
DELETE /api/v1/repos/o/r/releases/7/assets/3 null
DELETE /api/v1/repos/o/r/releases/7 null`
	if got := strings.Join(writes, "\n"); got != want {
		t.Errorf("\n%s", got)
	}

	bad := New(Config{BaseURL: srv.URL, Repo: "o/r", HTTP: srv.Client()})
	if _, err := bad.ReleaseList(ctx, 0); err == nil {
		t.Error("list with no token must fail")
	}
	if _, err := bad.ReleaseCreate(ctx, forge.NewRelease{Tag: "v2"}); err == nil {
		t.Error("create with no token must fail")
	}
	if _, err := bad.ReleaseAssetUpload(ctx, forge.Release{ID: 7}, "a.tgz", strings.NewReader("hi"), 2); err == nil {
		t.Error("upload with no token must fail")
	}
}

func TestReleaseTagDelete(t *testing.T) {
	var got string
	status := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		got = req.Method + " " + req.URL.EscapedPath()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	c := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok", HTTP: srv.Client()})
	// A tag that is not there is no error. A refusal is one.
	for code, fails := range map[int]bool{204: false, 404: false, 422: true, 500: true} {
		status = code
		if err := c.ReleaseTagDelete(context.Background(), "dev/a"); (err != nil) != fails {
			t.Errorf("%d: %v", code, err)
		}
	}
	if got != "DELETE /api/v1/repos/o/r/tags/dev%2Fa" {
		t.Errorf("sent %q", got)
	}
}
