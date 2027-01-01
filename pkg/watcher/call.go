package watcher

// A client can send a forge request through the watcher, so that one process sees each request.
// The client builds the request and reads the answer. The watcher only carries both.
// docs/Plans/watcher.md, "Every request goes through the watcher", gives the rules.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// Call is one forge request. The watcher does not keep it.
type Call struct {
	Method string      `json:"method"`
	URL    string      `json:"url"`
	Header http.Header `json:"header,omitempty"`
	Body   []byte      `json:"body,omitempty"`
	// Net names the proxy and certificate settings of the client. The watcher carries a call only
	// when its own settings match, so that a request never takes another way to the server.
	Net string `json:"net,omitempty"`
}

// Answer is what came back.
type Answer struct {
	Status int         `json:"status,omitempty"`
	Header http.Header `json:"header,omitempty"`
	Body   []byte      `json:"body,omitempty"`
	// With an Error, Sent tells that the request can have reached the server.
	Sent  bool   `json:"sent,omitempty"`
	Error string `json:"error,omitempty"`
}

// The limits of a carried call. A line of the socket holds maxLine bytes, and base64 adds a third.
const (
	maxCallBody   = 4 << 20
	maxAnswerBody = 11 << 20
)

// ErrUnknownResult says that a write left the client, and no answer came back. The client does
// not send it again.
var ErrUnknownResult = errors.New("the watcher lost the answer to a write, so the result is unknown. Look at the server before you run the command again")

// serving is true in the watcher process. Its own requests go straight to the server.
var serving atomic.Bool

// MarkServing says that this process is the watcher, so it must not send its requests to one.
func MarkServing() { serving.Store(true) }

// netSettings are the variables that change how a request reaches a server.
var netSettings = []string{
	"SSL_CERT_FILE", "SSL_CERT_DIR", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY",
	"http_proxy", "https_proxy", "no_proxy", "all_proxy",
}

// netMark is a short mark of the settings, with no value of a proxy in it.
func netMark(getenv func(string) string) string {
	var b strings.Builder
	for _, k := range netSettings {
		fmt.Fprintf(&b, "%s=%s\n", k, getenv(k))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:8])
}

// carry sends one call to the server.
func (s *Server) carry(ctx context.Context, c Call) Answer {
	if c.Net != netMark(s.getenv) {
		return Answer{Error: "the watcher has other network settings"}
	}
	req, err := http.NewRequestWithContext(ctx, c.Method, c.URL, bytes.NewReader(c.Body))
	if err != nil {
		return Answer{Error: "the watcher cannot build the request"}
	}
	if c.Header != nil {
		req.Header = c.Header
	}
	res, err := s.Carry.RoundTrip(req)
	if err != nil {
		return Answer{Sent: true, Error: err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswerBody+1))
	switch {
	case err != nil:
		return Answer{Sent: true, Error: err.Error()}
	case len(body) > maxAnswerBody:
		return Answer{Sent: true, Error: "the answer is too large for the watcher"}
	}
	return Answer{Status: res.StatusCode, Header: res.Header, Body: body}
}

type transport struct {
	dir, version string
	getenv       func(string) string
	next         http.RoundTripper
}

// Transport sends each request through the watcher of dir, when one runs. With no watcher, next
// sends it. A read that the watcher cannot answer goes to next. A write that the watcher may
// have sent is never sent again.
func Transport(dir, version string, getenv func(string) string, next http.RoundTripper) http.RoundTripper {
	return transport{dir: dir, version: version, getenv: getenv, next: next}
}

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if serving.Load() || t.getenv("VCS_WATCHER") == "off" || (req.URL.Scheme != "https" && req.URL.Scheme != "http") {
		return t.next.RoundTrip(req)
	}
	ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
	defer cancel()
	// The connect deadline also covers hello. The call below sets its own.
	c, err := connect(ctx, t.dir, t.version)
	if err != nil {
		return t.next.RoundTrip(req)
	}
	defer func() { _ = c.conn.Close() }()
	var body []byte
	if req.Body != nil {
		// A large or unknown body, such as a file upload, goes straight to the server.
		if req.ContentLength <= 0 || req.ContentLength > maxCallBody {
			return t.next.RoundTrip(req)
		}
		body, err = io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
	}
	direct := func() (*http.Response, error) {
		if body != nil {
			req.Body = io.NopCloser(bytes.NewReader(body))
		}
		return t.next.RoundTrip(req)
	}
	deadline, ok := req.Context().Deadline()
	if !ok {
		deadline = time.Time{}
	}
	if err := c.conn.SetDeadline(deadline); err != nil {
		return direct()
	}
	stop := context.AfterFunc(req.Context(), func() { _ = c.conn.Close() })
	defer stop()
	url := *req.URL
	url.User = nil
	header := req.Header.Clone()
	if u := req.URL.User; u != nil && header.Get("Authorization") == "" {
		pass, _ := u.Password()
		basic := &http.Request{Header: http.Header{}}
		basic.SetBasicAuth(u.Username(), pass)
		header.Set("Authorization", basic.Header.Get("Authorization"))
	}
	call := &Call{Method: req.Method, URL: url.String(), Header: header, Body: body, Net: netMark(t.getenv)}
	if err := c.out.Encode(Message{Type: "call", Call: call}); err != nil {
		// The watcher reads a whole line before it acts, so a line that did not leave is not sent.
		return direct()
	}
	read := req.Method == http.MethodGet || req.Method == http.MethodHead
	m, err := c.read()
	if ctxErr := req.Context().Err(); ctxErr != nil {
		return nil, ctxErr
	}
	switch {
	// A watcher of an older vcs knows no call, and sends nothing.
	case err == nil && m.Type == "error":
		return direct()
	case err == nil && m.Type == "answer" && m.Answer != nil && m.Answer.Error == "":
		a := m.Answer
		if a.Header == nil {
			a.Header = http.Header{}
		}
		return &http.Response{
			Status: fmt.Sprintf("%d %s", a.Status, http.StatusText(a.Status)), StatusCode: a.Status,
			Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: a.Header, Request: req,
			Body: io.NopCloser(bytes.NewReader(a.Body)), ContentLength: int64(len(a.Body)),
		}, nil
	case read || (err == nil && m.Answer != nil && !m.Answer.Sent):
		return direct()
	case err == nil && m.Answer != nil:
		return nil, fmt.Errorf("%w: %s", ErrUnknownResult, m.Answer.Error)
	}
	return nil, ErrUnknownResult
}

// talkCall answers one call message. The request ends when the client goes away.
func (s *Server) talkCall(ctx context.Context, c Call, gone <-chan struct{}, send func(Message)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-gone:
			cancel()
		case <-done:
		}
	}()
	a := s.carry(ctx, c)
	send(Message{Type: "answer", Answer: &a})
}
