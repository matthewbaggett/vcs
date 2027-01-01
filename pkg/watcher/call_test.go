//go:build !windows

package watcher

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// forge echoes the method, the token, and the body of each request, and counts them.
func forge(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Seen", r.Method+" "+r.Header.Get("Authorization"))
		if r.URL.Path == "/big" {
			_, _ = w.Write(make([]byte, maxAnswerBody+1))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(body)
	}))
	t.Cleanup(s.Close)
	return s, &n
}

// counted counts the requests that go straight to the server.
type counted struct{ n atomic.Int32 }

func (c *counted) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return http.DefaultTransport.RoundTrip(r)
}

func noEnv(string) string { return "" }

// reply is what a test looks at in a response.
type reply struct {
	status int
	seen   string
}

func send(t *testing.T, rt http.RoundTripper, method, url, body string) (reply, string, error) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "token t")
	res, err := rt.RoundTrip(req)
	if err != nil {
		return reply{}, "", err
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	return reply{res.StatusCode, res.Header.Get("X-Seen")}, string(got), err
}

func TestTheWatcherCarriesARequest(t *testing.T) {
	forgeSite, calls := forge(t)
	dir := shortDir(t)
	s, _ := serve(t, dir, time.Minute)
	s.getenv = noEnv
	direct := &counted{}
	rt := Transport(dir, "v1", noEnv, direct)

	res, body, err := send(t, rt, http.MethodPost, forgeSite.URL+"/x", "hello")
	if err != nil || res.status != http.StatusCreated || body != "hello" || res.seen != "POST token t" {
		t.Fatalf("%v %v %q", err, res, body)
	}
	if calls.Load() != 1 || direct.n.Load() != 0 {
		t.Errorf("the server saw %d, and %d went direct", calls.Load(), direct.n.Load())
	}
}

func TestWithNoWatcherTheClientCallsTheServer(t *testing.T) {
	forgeSite, _ := forge(t)
	direct := &counted{}
	for name, env := range map[string]func(string) string{
		"no watcher": noEnv,
		"off":        func(k string) string { return map[string]string{"VCS_WATCHER": "off"}[k] },
	} {
		if _, body, err := send(t, Transport(shortDir(t), "v1", env, direct), http.MethodPost, forgeSite.URL, "b"); err != nil || body != "b" {
			t.Errorf("%s: %v %q", name, err, body)
		}
	}
	if direct.n.Load() != 2 {
		t.Errorf("%d went direct", direct.n.Load())
	}
}

// A watcher with other proxy or certificate settings sends nothing, so the client does.
func TestAWatcherWithOtherSettingsIsLeftOut(t *testing.T) {
	forgeSite, calls := forge(t)
	dir := shortDir(t)
	s, _ := serve(t, dir, time.Minute)
	s.getenv = func(k string) string { return map[string]string{"HTTPS_PROXY": "http://other"}[k] }
	direct := &counted{}
	if _, body, err := send(t, Transport(dir, "v1", noEnv, direct), http.MethodPost, forgeSite.URL, "b"); err != nil || body != "b" {
		t.Fatalf("%v %q", err, body)
	}
	if calls.Load() != 1 || direct.n.Load() != 1 {
		t.Errorf("the server saw %d, and %d went direct", calls.Load(), direct.n.Load())
	}
}

// A read with an answer that does not fit goes again, direct. A write never does.
func TestALargeAnswer(t *testing.T) {
	forgeSite, calls := forge(t)
	dir := shortDir(t)
	s, _ := serve(t, dir, time.Minute)
	s.getenv = noEnv
	direct := &counted{}
	rt := Transport(dir, "v1", noEnv, direct)
	if _, body, err := send(t, rt, http.MethodGet, forgeSite.URL+"/big", ""); err != nil || len(body) != maxAnswerBody+1 {
		t.Fatalf("read: %v %d", err, len(body))
	}
	if _, _, err := send(t, rt, http.MethodPost, forgeSite.URL+"/big", "b"); !errors.Is(err, ErrUnknownResult) {
		t.Errorf("write: %v", err)
	}
	if calls.Load() != 3 || direct.n.Load() != 1 {
		t.Errorf("the server saw %d, and %d went direct", calls.Load(), direct.n.Load())
	}
}

// A watcher that goes away after it got a write leaves the result unknown, and the client does
// not send the write again. A watcher of an older vcs says it knows no call, and sends nothing.
func TestALostAndAnOldWatcher(t *testing.T) {
	forgeSite, calls := forge(t)
	for _, c := range []struct {
		name, reply string
		direct      int32
		unknown     bool
	}{
		{"lost", "", 0, true},
		{"old", `{"type":"error","error":"unknown message call"}`, 1, false},
	} {
		dir := shortDir(t)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", filepath.Join(dir, "watcher.sock"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		// A client talks to a private socket only.
		if err := os.Chmod(filepath.Join(dir, "watcher.sock"), 0o600); err != nil {
			t.Fatal(err)
		}
		greeted := make(chan struct{})
		go func() {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			in := bufio.NewScanner(conn)
			in.Scan()
			_ = json.NewEncoder(conn).Encode(Message{Type: "hello", Protocol: Protocol})
			in.Scan()
			close(greeted)
			if c.reply != "" {
				_, _ = io.WriteString(conn, c.reply+"\n")
			}
		}()
		direct, before := &counted{}, calls.Load()
		_, _, err = send(t, Transport(dir, "v1", noEnv, direct), http.MethodPost, forgeSite.URL, "b")
		if errors.Is(err, ErrUnknownResult) != c.unknown || direct.n.Load() != c.direct || calls.Load()-before != c.direct {
			t.Errorf("%s: err %v, direct %d", c.name, err, direct.n.Load())
		}
		select {
		case <-greeted:
		default:
			t.Errorf("%s: the client never reached the fake watcher", c.name)
		}
	}
}
