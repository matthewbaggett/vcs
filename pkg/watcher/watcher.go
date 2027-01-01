// Package watcher holds the one background process of a user: its private socket, its lock, and
// the messages that a client and the watcher send. docs/Plans/watcher.md is the design.
package watcher

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Protocol is the number of the message format. A client and a watcher must share it.
const Protocol = 1

// IdleStop is how long the watcher waits with no client before it stops.
const IdleStop = 10 * time.Minute

// checkBinary is how often the watcher looks at its binary on disk.
const checkBinary = 5 * time.Second

// The faults that a caller tells apart.
var (
	ErrRunning    = errors.New("a watcher already runs")
	ErrNotRunning = errors.New("no watcher runs")
	// ErrRestart says that the watcher stops for a new binary. Start one and ask again.
	ErrRestart = errors.New("the watcher restarts")
)

// Message is one line on the socket.
type Message struct {
	Type     string `json:"type"` // hello, status, stop, watch, snapshot, call, answer, restart, or error
	Protocol int    `json:"protocol,omitempty"`
	Version  string `json:"version,omitempty"`
	PID      int    `json:"pid,omitempty"`
	Since    string `json:"since,omitempty"`
	Clients  int    `json:"clients,omitempty"`
	// Queue holds the planned reads, in a status answer.
	Queue []Planned `json:"queue,omitempty"`
	Error string    `json:"error,omitempty"`
	// Watch is what a watch message asks for.
	Watch *Watch `json:"watch,omitempty"`
	// PR and Snapshot are the state of one pull request.
	PR       int             `json:"pr,omitempty"`
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
	// Call is a request to carry, and Answer is what came back.
	Call   *Call   `json:"call,omitempty"`
	Answer *Answer `json:"answer,omitempty"`
}

// maxLine is the longest message on the socket. A snapshot holds each comment of a pull request.
const maxLine = 16 << 20

func scanner(conn net.Conn) *bufio.Scanner {
	in := bufio.NewScanner(conn)
	in.Buffer(nil, maxLine)
	return in
}

// Dir names the folder of the socket and the lock: vcs/ under XDG_RUNTIME_DIR, else under the
// cache folder of the user.
func Dir(getenv func(string) string) (string, error) {
	if d := getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(d) {
		return filepath.Join(d, "vcs"), nil
	}
	if d := getenv("XDG_CACHE_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "vcs"), nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find the cache folder: %w", err)
	}
	return filepath.Join(d, "vcs"), nil
}

func socketPath(dir string) string { return filepath.Join(dir, "watcher.sock") }

// Server is a watcher that holds the lock and listens.
type Server struct {
	// Reader reads a pull request for the watch messages. Set it before Serve.
	Reader Reader
	// Binary is the file that this watcher runs from. When another file takes its place, the
	// watcher tells each watching client to restart, and stops. Empty turns the check off. Set
	// it before Serve.
	Binary string
	// Carry sends the request of a call message. A nil value takes the default transport.
	Carry       http.RoundTripper
	getenv      func(string) string
	check       time.Duration
	replaced    atomic.Bool
	watching    map[net.Conn]func(Message)
	minInterval time.Duration
	holds       map[string]time.Time // by forge host, the end of a slow-down
	feeds       map[string]*feed
	reads       sync.WaitGroup

	version string
	idle    time.Duration
	started time.Time
	lock    *os.File
	ln      net.Listener
	path    string

	mu      sync.Mutex
	clients map[net.Conn]bool
	timer   *time.Timer
	stop    chan struct{}
	once    sync.Once
}

// Listen takes the lock in dir and opens the socket. It returns ErrRunning when another watcher
// holds the lock. idle is how long the server waits with no client before it stops.
func Listen(dir, version string, idle time.Duration) (*Server, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := private(dir); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "watcher.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(lock); err != nil {
		_ = lock.Close()
		return nil, ErrRunning
	}
	// This process holds the lock, so an old watcher left any socket file here.
	ln, err := open(socketPath(dir))
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	return &Server{
		version: version, idle: idle, started: time.Now(), lock: lock, ln: ln, path: socketPath(dir),
		clients: map[net.Conn]bool{}, stop: make(chan struct{}), minInterval: MinInterval, feeds: map[string]*feed{},
		check: checkBinary, watching: map[net.Conn]func(Message){}, holds: map[string]time.Time{}, Carry: http.DefaultTransport, getenv: os.Getenv,
	}, nil
}

// open listens at path. It makes the socket under a second name, sets its mode, and only then
// gives it its name. So no client ever sees a socket that other users can open.
func open(path string) (net.Listener, error) {
	made := path + ".new"
	for _, p := range []string{path, made} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", made)
	if err != nil {
		return nil, fmt.Errorf("open the socket %s: %w", path, err)
	}
	// The listener knows the first name only, so Serve removes the socket itself.
	if u, ok := ln.(*net.UnixListener); ok {
		u.SetUnlinkOnClose(false)
	}
	// The folder already keeps other users out. The mode of the socket is a second guard.
	err = os.Chmod(made, 0o600)
	if err == nil {
		err = os.Rename(made, path)
	}
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	return ln, nil
}

// Serve answers clients until a stop message, the end of ctx, or the idle time. It then closes
// the socket and frees the lock.
func (s *Server) Serve(ctx context.Context) error {
	var wg sync.WaitGroup
	s.mu.Lock()
	s.timer = time.AfterFunc(s.idle, s.idleOut)
	s.mu.Unlock()
	// reads is the context of each forge read. It ends with the watcher.
	reads, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-ctx.Done():
			s.Stop()
		case <-s.stop:
		}
		cancel()
		_ = s.ln.Close()
	}()
	if s.Binary != "" {
		// A file that is not there now has no state to compare with, so the check stays off.
		if first, err := os.Stat(s.Binary); err == nil {
			wg.Go(func() { s.watchBinary(first) })
		}
	}
	var fault error
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				fault = err
			}
			break
		}
		s.join(conn)
		wg.Go(func() {
			defer s.leave(conn)
			s.talk(reads, conn)
		})
	}
	s.Stop()
	// This process still holds the lock, so no other watcher made the socket at this name.
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		fault = errors.Join(fault, err)
	}
	// Closing the file frees the lock. It comes before the clients hear of a restart, so that
	// the next watcher can start at once.
	fault = errors.Join(fault, s.lock.Close())
	s.mu.Lock()
	s.timer.Stop()
	var told []func(Message)
	if s.replaced.Load() {
		for _, send := range s.watching {
			told = append(told, send)
		}
	}
	s.mu.Unlock()
	for _, send := range told {
		send(Message{Type: "restart"})
	}
	s.mu.Lock()
	for conn := range s.clients {
		_ = conn.Close()
	}
	s.mu.Unlock()
	wg.Wait()
	cancel()
	s.reads.Wait()
	return fault
}

// watchBinary stops the watcher when the file at Binary is no longer the one that was first.
func (s *Server) watchBinary(first fs.FileInfo) {
	tick := time.NewTicker(s.check)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-tick.C:
		}
		now, err := os.Stat(s.Binary)
		// An installer can remove the old file before it writes the new one. Wait for it.
		if err != nil {
			continue
		}
		if !os.SameFile(first, now) || !now.ModTime().Equal(first.ModTime()) || now.Size() != first.Size() {
			s.replaced.Store(true)
			s.Stop()
			return
		}
	}
}

// Stop ends Serve. It is safe to call more than once.
func (s *Server) Stop() { s.once.Do(func() { close(s.stop) }) }

func (s *Server) idleOut() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.clients) == 0 {
		s.Stop()
	}
}

func (s *Server) join(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clients[conn] = true
	s.timer.Stop()
}

func (s *Server) leave(conn net.Conn) {
	_ = conn.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, conn)
	delete(s.watching, conn)
	if len(s.clients) == 0 {
		s.timer.Reset(s.idle)
	}
}

// talk answers one client. The first message must be hello with the same protocol number.
func (s *Server) talk(ctx context.Context, conn net.Conn) {
	in, enc := scanner(conn), json.NewEncoder(conn)
	var writes sync.Mutex
	// send writes one message. A client that reads nothing for 10 seconds loses its connection.
	send := func(m Message) {
		writes.Lock()
		defer writes.Unlock()
		err := conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err == nil {
			err = enc.Encode(m)
		}
		if err != nil {
			_ = conn.Close()
		}
	}
	var forwards sync.WaitGroup
	gone := make(chan struct{})
	defer forwards.Wait()
	defer close(gone)
	greeted := false
	for in.Scan() {
		var m Message
		if err := json.Unmarshal(in.Bytes(), &m); err != nil {
			send(Message{Type: "error", Error: "a message is one JSON object on one line"})
			return
		}
		switch {
		case m.Type == "hello" && m.Protocol == Protocol:
			greeted = true
			send(Message{Type: "hello", Protocol: Protocol, Version: s.version})
		case m.Type == "hello":
			send(Message{Type: "error", Protocol: Protocol, Version: s.version,
				Error: fmt.Sprintf("the watcher speaks protocol %d, not %d", Protocol, m.Protocol)})
			return
		case !greeted:
			send(Message{Type: "error", Error: "send hello first"})
			return
		case m.Type == "watch" && m.Watch != nil && m.Watch.valid():
			s.mu.Lock()
			s.watching[conn] = send
			s.mu.Unlock()
			ch, leave := s.subscribe(ctx, *m.Watch)
			forwards.Go(func() {
				defer leave()
				for {
					select {
					case <-gone:
						return
					case got := <-ch:
						send(got)
					}
				}
			})
		case m.Type == "watch":
			send(Message{Type: "error", Error: "a watch names kind, base, repo, and pr"})
		case m.Type == "call" && m.Call != nil:
			call := *m.Call
			forwards.Go(func() { s.talkCall(ctx, call, gone, send) })
		case m.Type == "status":
			s.mu.Lock()
			// The caller is not one of the clients that it asks about.
			n := len(s.clients) - 1
			queue := s.queue()
			s.mu.Unlock()
			send(Message{Type: "status", Protocol: Protocol, Version: s.version, PID: os.Getpid(),
				Since: s.started.UTC().Format(time.RFC3339), Clients: n, Queue: queue})
		case m.Type == "stop":
			send(Message{Type: "stop"})
			s.Stop()
			return
		default:
			send(Message{Type: "error", Error: "unknown message " + m.Type})
		}
	}
}

// client is one connection that said hello.
type client struct {
	conn net.Conn
	in   *bufio.Scanner
	out  *json.Encoder
}

func (c *client) read() (Message, error) {
	var r Message
	if !c.in.Scan() {
		return r, errors.Join(errors.New("the watcher closed the connection"), c.in.Err())
	}
	err := json.Unmarshal(c.in.Bytes(), &r)
	return r, err
}

func (c *client) exchange(m Message) (Message, error) {
	if err := c.out.Encode(m); err != nil {
		return Message{}, err
	}
	r, err := c.read()
	if err == nil && r.Type == "error" {
		err = errors.New(r.Error)
	}
	return r, err
}

// connect opens a connection to the watcher of dir and says hello. It returns ErrNotRunning when
// no watcher listens. The connection ends at the deadline of ctx.
func connect(ctx context.Context, dir, version string) (*client, error) {
	path := socketPath(dir)
	// Nothing goes to a socket that another user could have made.
	for _, p := range []string{dir, path} {
		if err := private(p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, ErrNotRunning
			}
			return nil, err
		}
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, ErrNotRunning
	}
	if end, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(end); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	c := &client{conn: conn, in: scanner(conn), out: json.NewEncoder(conn)}
	if _, err := c.exchange(Message{Type: "hello", Protocol: Protocol, Version: version}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

// Ask connects to the watcher of dir, sends one message, and returns the answer. It returns
// ErrNotRunning when no watcher listens.
func Ask(ctx context.Context, dir, version, kind string) (Message, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := connect(ctx, dir, version)
	if err != nil {
		return Message{}, err
	}
	defer func() { _ = c.conn.Close() }()
	return c.exchange(Message{Type: kind})
}

// Follow asks the watcher of dir for one pull request, and calls each with every snapshot and
// read error. It returns when each returns false, or ctx ends, or the connection drops. It
// returns ErrRestart when the watcher stops for a new binary.
func Follow(ctx context.Context, dir, version string, w Watch, each func(Message) bool) error {
	c, err := connect(ctx, dir, version)
	if err != nil {
		return err
	}
	defer func() { _ = c.conn.Close() }()
	// A read that waits ends when ctx does.
	stop := context.AfterFunc(ctx, func() { _ = c.conn.Close() })
	defer stop()
	if err := c.out.Encode(Message{Type: "watch", Watch: &w}); err != nil {
		return err
	}
	for {
		m, err := c.read()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		if m.Type == "restart" {
			return ErrRestart
		}
		if !each(m) {
			return nil
		}
	}
}
