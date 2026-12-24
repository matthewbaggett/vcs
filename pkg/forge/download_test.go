package forge

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func withToken(req *http.Request) { req.Header.Set("Authorization", "token s3cret") }

func TestDownloadKeepsTheTokenOnTheOrigin(t *testing.T) {
	var home *httptest.Server
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("the other host got %q", got)
		}
		switch r.URL.Path {
		case "/back":
			http.Redirect(w, r, home.URL+"/after", http.StatusFound)
		default:
			_, _ = w.Write([]byte("stored"))
		}
	}))
	defer other.Close()
	home = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/after":
			if auth != "" {
				t.Errorf("the token came back after another host: %q", auth)
			}
		default:
			if auth != "token s3cret" {
				t.Errorf("%s: the server got %q", r.URL.Path, auth)
			}
		}
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/blob?sig=hidden", http.StatusFound)
		case "/round":
			http.Redirect(w, r, other.URL+"/back", http.StatusFound)
		case "/near":
			http.Redirect(w, r, "/file", http.StatusSeeOther)
		default:
			_, _ = w.Write([]byte("local " + r.URL.Path))
		}
	}))
	defer home.Close()

	for address, want := range map[string]string{
		home.URL + "/file":   "local /file",
		"/file":              "local /file",
		home.URL + "/near":   "local /file",
		home.URL + "/away":   "stored",
		home.URL + "/round":  "local /after",
		other.URL + "/asset": "stored",
	} {
		var b bytes.Buffer
		n, err := Download(context.Background(), home.Client(), home.URL, address, withToken, &b)
		if err != nil || b.String() != want || n != int64(len(want)) {
			t.Errorf("%s: got %q, %d, %v", address, b.String(), n, err)
		}
	}
}

func TestDownloadErrors(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/dead":
			http.Redirect(w, r, gone.URL+"/x?sig=hidden", http.StatusFound)
		case "/bad":
			w.Header().Set("Location", "http://[::1?sig=hidden")
			w.WriteHeader(http.StatusFound)
		case "/blank":
			w.WriteHeader(http.StatusFound)
		case "/broken":
			w.WriteHeader(http.StatusInternalServerError)
		case "/short":
			w.Header().Set("Content-Length", "10")
			_, _ = w.Write([]byte("abc"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	for address, want := range map[string]string{
		"":                  "no address",
		"%zz":               "no address",
		"ftp://example/x":   "https",
		"/loop":             "redirects",
		"/dead":             "failed",
		"/bad":              "failed",
		"/blank":            "no address",
		"/broken":           "answered 500",
		"/short":            "stopped",
		"/missing":          "not found",
		other.URL + "/miss": "no token",
	} {
		_, err := Download(context.Background(), srv.Client(), srv.URL, address, withToken, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", address, err, want)
			continue
		}
		if strings.Contains(err.Error(), "hidden") || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%q: the message holds a secret: %v", address, err)
		}
	}
	if _, err := Download(context.Background(), srv.Client(), srv.URL, "/missing", withToken, &bytes.Buffer{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
	if _, err := Download(context.Background(), srv.Client(), ":", "/x", withToken, &bytes.Buffer{}); err == nil {
		t.Error("a bad server address passed")
	}
}

// An https server must not send the call on to http.
func TestDownloadRefusesADowngrade(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the call went to http")
	}))
	defer plain.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/x", http.StatusFound)
	}))
	defer srv.Close()
	_, err := Download(context.Background(), srv.Client(), srv.URL, "/x", withToken, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("got %v", err)
	}
}
