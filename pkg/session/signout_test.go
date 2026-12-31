package session

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// logoutServer takes a session until a sign-out with both cookies, when it obeys one.
func logoutServer(t *testing.T, obeys bool) (*httptest.Server, *bool) {
	t.Helper()
	out := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/logout" {
			_, s := r.Cookie("session")
			_, p := r.Cookie("persistent")
			out = obeys && r.Method == http.MethodPost && s == nil && p == nil
			return
		}
		if out {
			w.WriteHeader(http.StatusSeeOther)
		}
	}))
	t.Cleanup(s.Close)
	return s, &out
}

func TestSignOut(t *testing.T) {
	s, out := logoutServer(t, true)
	if err := SignOut(context.Background(), s.URL+"/", "session", "v", Cookie{"persistent", "p"}); err != nil || !*out {
		t.Errorf("%v %v", err, *out)
	}
	s, _ = logoutServer(t, false)
	if err := SignOut(context.Background(), s.URL, "session", "v", Cookie{}); err == nil {
		t.Error("a server that kept the session gave no error")
	}
	s.Close()
	if err := SignOut(context.Background(), s.URL, "session", "v", Cookie{}); err == nil {
		t.Error("a server that does not answer gave no error")
	}
}
