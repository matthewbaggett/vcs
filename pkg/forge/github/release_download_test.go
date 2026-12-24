package github

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestReleaseAssetGet(t *testing.T) {
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "" {
			t.Error("the storage host got the token")
		}
		_, _ = w.Write([]byte("data"))
	}))
	t.Cleanup(storage.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/repos/o/r/releases/assets/3" || req.Header.Get("Authorization") != "Bearer tok" ||
			req.Header.Get("Accept") != "application/octet-stream" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		http.Redirect(w, req, storage.URL+"/blob", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	c := New(Config{BaseURL: srv.URL, Repo: "o/r", Token: "tok", HTTP: srv.Client()})
	var b bytes.Buffer
	n, err := c.ReleaseAssetGet(context.Background(), forge.ReleaseAsset{ID: 3}, &b)
	if err != nil || n != 4 || b.String() != "data" {
		t.Fatalf("got %q, %d, %v", b.String(), n, err)
	}
}
