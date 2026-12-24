package forgejo

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// A private repository answers 404 without the token. The token and the netrc login both work.
func TestReleaseAssetGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		user, pass, _ := req.BasicAuth()
		if req.Header.Get("Authorization") != "token tok" && (user != "me" || pass != "pw") {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write([]byte("data"))
	}))
	t.Cleanup(srv.Close)
	asset := forge.ReleaseAsset{ID: 3, URL: srv.URL + "/o/r/releases/download/v1/a.tgz"}
	for _, cfg := range []Config{{Token: "tok"}, {Login: "me", Password: "pw"}} {
		cfg.BaseURL, cfg.Repo, cfg.HTTP = srv.URL, "o/r", srv.Client()
		var b bytes.Buffer
		n, err := New(cfg).ReleaseAssetGet(context.Background(), asset, &b)
		if err != nil || n != 4 || b.String() != "data" {
			t.Errorf("got %q, %d, %v", b.String(), n, err)
		}
	}
}
