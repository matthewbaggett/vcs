package github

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
	var writes []string
	var base string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		one := `{"id":7,"tag_name":"v1","name":null,"body":null,"published_at":null,"draft":true,"upload_url":"` + base +
			`/up/7/assets{?name,label}","assets":[{"id":3,"name":"a.tgz","size":2,"browser_download_url":"d"}]}`
		if req.Method == http.MethodGet {
			_, _ = w.Write([]byte("[" + one + "]"))
			return
		}
		body, _ := io.ReadAll(req.Body)
		writes = append(writes, strings.TrimSpace(req.Method+" "+req.URL.RequestURI()+" "+string(body)))
		switch {
		case strings.HasSuffix(req.URL.Path, "/assets") && req.URL.Query().Get("name") == "taken":
			w.WriteHeader(http.StatusUnprocessableEntity)
		case strings.HasSuffix(req.URL.Path, "/assets"):
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":4,"name":"a.tgz","browser_download_url":"d2"}`))
		case req.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write([]byte(one))
		}
	}))
	t.Cleanup(srv.Close)
	base = srv.URL
	c, ctx := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok", HTTP: srv.Client()}), context.Background()

	all, err := c.ReleaseList(ctx, 0)
	if err != nil || len(all) != 1 || all[0].ID != 7 || all[0].Title != "" || len(all[0].Assets) != 1 {
		t.Fatalf("list: %+v %v", all, err)
	}
	if _, err := c.ReleaseCreate(ctx, forge.NewRelease{Tag: "v2", Title: "Two", Target: "main"}); err != nil {
		t.Error(err)
	}
	title, body, target, no := "T", "B", "dev", false
	if _, err := c.ReleaseEdit(ctx, 7, forge.ReleaseEdit{Title: &title, Body: &body, Target: &target, Draft: &no, Prerelease: &no}); err != nil {
		t.Error(err)
	}
	if a, err := c.ReleaseAssetUpload(ctx, all[0], "a.tgz", strings.NewReader("hi"), 2); err != nil || a.URL != "d2" {
		t.Errorf("upload: %+v %v", a, err)
	}
	if _, err := c.ReleaseAssetUpload(ctx, all[0], "taken", strings.NewReader("hi"), 2); err == nil {
		t.Error("a refused upload must fail")
	}
	if err := c.ReleaseAssetDelete(ctx, 7, 3); err != nil {
		t.Error(err)
	}
	if err := c.ReleaseDelete(ctx, 7); err != nil {
		t.Error(err)
	}
	want := `POST /repos/o/r/releases {"body":"","draft":false,"name":"Two","prerelease":false,"tag_name":"v2","target_commitish":"main"}
PATCH /repos/o/r/releases/7 {"body":"B","draft":false,"name":"T","prerelease":false,"target_commitish":"dev"}
POST /up/7/assets?name=a.tgz hi
POST /up/7/assets?name=taken hi
DELETE /repos/o/r/releases/assets/3
DELETE /repos/o/r/releases/7`
	if got := strings.Join(writes, "\n"); got != want {
		t.Errorf("\n%s", got)
	}

	// The token never goes to another host.
	n := len(writes)
	for _, addr := range []string{"", "https://evil.example/assets", "https://uploads.github.com/assets"} {
		if _, err := c.ReleaseAssetUpload(ctx, forge.Release{UploadURL: addr}, "a", strings.NewReader("x"), 1); err == nil {
			t.Errorf("%q must fail", addr)
		}
	}
	if len(writes) != n {
		t.Error("a refused address got a request")
	}
	public := New(Config{Repo: "o/r"})
	const route = "https://uploads.github.com/repos/o/r/releases/1/assets"
	got, err := public.uploadAddress(route+"{?name,label}", "a+b")
	if err != nil || got != route+"?name=a%2Bb" {
		t.Errorf("public: %q %v", got, err)
	}
	bad := New(Config{BaseURL: srv.URL, Repo: "o/r", HTTP: srv.Client()})
	if _, err := bad.ReleaseCreate(ctx, forge.NewRelease{Tag: "v2"}); err == nil {
		t.Error("create with no token must fail")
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
	// GitHub answers 422 for a tag that is not there.
	for code, fails := range map[int]bool{204: false, 404: false, 422: false, 500: true} {
		status = code
		if err := c.ReleaseTagDelete(context.Background(), "dev/a b"); (err != nil) != fails {
			t.Errorf("%d: %v", code, err)
		}
	}
	if got != "DELETE /repos/o/r/git/refs/tags/dev/a%20b" {
		t.Errorf("sent %q", got)
	}
}
