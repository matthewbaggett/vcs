package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

func TestCIArtifactsList(t *testing.T) {
	var asked string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		_, _ = w.Write([]byte(`{"total_count":2,"artifacts":[{"id":31,"name":"videos","size_in_bytes":2048,"expired":false},{"id":30,"name":"old","size_in_bytes":9,"expired":true}]}`))
	})
	arts, err := c.CIArtifacts(context.Background(), 51422704032)
	if err != nil {
		t.Fatal(err)
	}
	if asked != "/repos/o/r/actions/runs/51422704032/artifacts" {
		t.Errorf("path %q", asked)
	}
	want := []forge.Artifact{{ID: 31, Name: "videos", Size: 2048}, {ID: 30, Name: "old", Size: 9, Expired: true}}
	if fmt.Sprint(arts) != fmt.Sprint(want) {
		t.Errorf("got %+v", arts)
	}
}

func TestCIArtifactsPages(t *testing.T) {
	pages := 0
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		pages++
		n := 100
		if r.URL.Query().Get("page") == "2" {
			n = 1
		}
		rows := make([]string, n)
		for i := range rows {
			rows[i] = fmt.Sprintf(`{"id":%d,"name":"a%d"}`, i+1, i)
		}
		_, _ = w.Write([]byte(`{"artifacts":[` + strings.Join(rows, ",") + `]}`))
	})
	arts, err := c.CIArtifacts(context.Background(), 1)
	if err != nil || len(arts) != 101 || pages != 2 {
		t.Errorf("%d rows, %d pages, %v", len(arts), pages, err)
	}
}

func TestCIArtifactsErrors(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	if _, err := c.CIArtifacts(context.Background(), 1); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("404: %v", err)
	}
	c = newServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[`)) })
	if _, err := c.CIArtifacts(context.Background(), 1); err == nil {
		t.Error("bad JSON gave no error")
	}
}

// The API answers 302 to a storage host. The token goes to the API only.
func TestCIArtifactGetRedirect(t *testing.T) {
	var storageAuth string
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		storageAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("PK-zip-bytes"))
	}))
	t.Cleanup(storage.Close)
	var apiAuth string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		apiAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/repos/o/r/actions/artifacts/31/zip" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, storage.URL+"/blob?sig=secret", http.StatusFound)
	})
	var buf bytes.Buffer
	n, err := c.CIArtifactGet(context.Background(), forge.Artifact{ID: 31, Name: "videos"}, &buf)
	if err != nil || n != 12 || buf.String() != "PK-zip-bytes" {
		t.Fatalf("%d %q %v", n, buf.String(), err)
	}
	if apiAuth != "Bearer tok" || storageAuth != "" {
		t.Errorf("api auth %q, storage auth %q", apiAuth, storageAuth)
	}
}

func TestCIArtifactGetDirect(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("zip")) })
	var buf bytes.Buffer
	if n, err := c.CIArtifactGet(context.Background(), forge.Artifact{ID: 1}, &buf); err != nil || n != 3 {
		t.Errorf("%d %v", n, err)
	}
}

func TestCIArtifactGetFailures(t *testing.T) {
	for status, check := range map[int]func(error) bool{
		http.StatusNotFound: func(err error) bool { return errors.Is(err, forge.ErrNotFound) },
		http.StatusGone:     func(err error) bool { return errors.Is(err, errExpired) },
		http.StatusForbidden: func(err error) bool {
			var fe *forge.Error
			return errors.As(err, &fe) && fe.Status == http.StatusForbidden
		},
	} {
		c := newServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		if _, err := c.CIArtifactGet(context.Background(), forge.Artifact{ID: 1}, &bytes.Buffer{}); !check(err) {
			t.Errorf("%d: %v", status, err)
		}
	}
}

// A storage host that redirects again, or fails, gives an error that holds no signature.
func TestCIArtifactGetStorageFaults(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"second redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/again", http.StatusFound) },
		"storage error":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
	} {
		storage := httptest.NewServer(h)
		c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, storage.URL+"/blob?sig=secret", http.StatusFound)
		})
		_, err := c.CIArtifactGet(context.Background(), forge.Artifact{ID: 1}, &bytes.Buffer{})
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", name, err)
		}
		storage.Close()
	}
}
