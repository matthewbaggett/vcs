package forgejo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.grey.ooo/packages/vcs/pkg/forge"
)

// webSite accepts the session cookie live on every web route.
func webSite(t *testing.T, refuse int) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("session"); err != nil || c.Value != "live" {
			w.WriteHeader(refuse)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestWebRoutesRenewARefusedSessionOnce(t *testing.T) {
	ctx := context.Background()
	for _, refuse := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		s := webSite(t, refuse)
		renewals := 0
		client := func(renewed string) *Client {
			return New(Config{BaseURL: s.URL, Repo: "o/r", CookieName: "session", Cookie: "dead",
				Renew: func(context.Context) (string, string, error) {
					renewals++
					return "session", renewed, nil
				}})
		}
		if err := client("live").webPost(ctx, "/o/r/actions/runs/1/rerun"); err != nil {
			t.Errorf("%d: post after renewal: %v", refuse, err)
		}
		if code, _, err := client("live").web(ctx, http.MethodGet, "projects", "", nil); err != nil || code != http.StatusOK {
			t.Errorf("%d: page after renewal: %d %v", refuse, code, err)
		}
		// The same cookie again has no point, so the first answer stands.
		err := client("dead").webPost(ctx, "/o/r/actions/runs/1/rerun")
		if !errors.Is(err, forge.ErrNotFound) && refuse == http.StatusNotFound {
			t.Errorf("unrenewed: %v", err)
		}
		if renewals != 3 {
			t.Errorf("%d: renewals %d", refuse, renewals)
		}
	}
}
