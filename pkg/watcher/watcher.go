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
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Protocol is the number of the message format. A client and a watcher must share it.
const Protocol = 1

// IdleStop is how long the watcher waits with no client before it stops.
const IdleStop = 10 * time.Minute

// The faults that a caller tells apart.
var (
	ErrRunning    = errors.New("a watcher already runs")
	ErrNotRunning = errors.New("no watcher runs")
)

// Message is one line on the socket.
type Message struct {
	Type     string `json:"type"` // hello, status, stop, or error
	Protocol int    `json:"protocol,omitempty"`
	Version  string `json:"version,omitempty"`
	PID      int    `json:"pid,omitempty"`
	Since    string `json:"since,omitempty"`
	Clients  int    `json:"clients,omitempty"`
	Error    string `json:"error,omitempty"`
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
	version string
	idle    time.Duration
	started time.Time
	lock    *os.File
	ln      net.Listener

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
	path := socketPath(dir)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_ = lock.Close()
		return nil, err
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	if err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("open the socket %s: %w", path, err)
	}
	// The folder already keeps other users out. The mode of the socket is a second guard.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		_ = lock.Close()
		return nil, err
	}
	return &Server{
		version: version, idle: idle, started: time.Now(), lock: lock, ln: ln,
		clients: map[net.Conn]bool{}, stop: make(chan struct{}),
	}, nil
}

// Serve answers clients until a stop message, the end of ctx, or the idle time. It then closes
// the socket and frees the lock.
func (s *Server) Serve(ctx context.Context) error {
	var wg sync.WaitGroup
	s.mu.Lock()
	s.timer = time.AfterFunc(s.idle, s.idleOut)
	s.mu.Unlock()
	go func() {
		select {
		case <-ctx.Done():
			s.Stop()
		case <-s.stop:
		}
		_ = s.ln.Close()
	}()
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
			s.talk(conn)
		})
	}
	s.Stop()
	s.mu.Lock()
	s.timer.Stop()
	for conn := range s.clients {
		_ = conn.Close()
	}
	s.mu.Unlock()
	wg.Wait()
	// Closing the file frees the lock.
	return errors.Join(fault, s.lock.Close())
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
	if len(s.clients) == 0 {
		s.timer.Reset(s.idle)
	}
}

// talk answers one client. The first message must be hello with the same protocol number.
func (s *Server) talk(conn net.Conn) {
	in, out := bufio.NewScanner(conn), json.NewEncoder(conn)
	greeted := false
	for in.Scan() {
		var m Message
		if err := json.Unmarshal(in.Bytes(), &m); err != nil {
			_ = out.Encode(Message{Type: "error", Error: "a message is one JSON object on one line"})
			return
		}
		switch {
		case m.Type == "hello" && m.Protocol == Protocol:
			greeted = true
			_ = out.Encode(Message{Type: "hello", Protocol: Protocol, Version: s.version})
		case m.Type == "hello":
			_ = out.Encode(Message{Type: "error", Protocol: Protocol, Version: s.version,
				Error: fmt.Sprintf("the watcher speaks protocol %d, not %d", Protocol, m.Protocol)})
			return
		case !greeted:
			_ = out.Encode(Message{Type: "error", Error: "send hello first"})
			return
		case m.Type == "status":
			s.mu.Lock()
			// The caller is not one of the clients that it asks about.
			n := len(s.clients) - 1
			s.mu.Unlock()
			_ = out.Encode(Message{Type: "status", Protocol: Protocol, Version: s.version, PID: os.Getpid(),
				Since: s.started.UTC().Format(time.RFC3339), Clients: n})
		case m.Type == "stop":
			_ = out.Encode(Message{Type: "stop"})
			s.Stop()
			return
		default:
			_ = out.Encode(Message{Type: "error", Error: "unknown message " + m.Type})
		}
	}
}

// Ask connects to the watcher of dir, says hello, sends one message, and returns the answer. It
// returns ErrNotRunning when no watcher listens.
func Ask(ctx context.Context, dir, version, kind string) (Message, error) {
	path := socketPath(dir)
	// Nothing goes to a socket that another user could have made.
	for _, p := range []string{dir, path} {
		if err := private(p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return Message{}, ErrNotRunning
			}
			return Message{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return Message{}, ErrNotRunning
	}
	defer func() { _ = conn.Close() }()
	if end, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(end); err != nil {
			return Message{}, err
		}
	}
	in, out := bufio.NewScanner(conn), json.NewEncoder(conn)
	exchange := func(m Message) (Message, error) {
		var r Message
		if err := out.Encode(m); err != nil {
			return r, err
		}
		if !in.Scan() {
			return r, errors.Join(errors.New("the watcher closed the connection"), in.Err())
		}
		if err := json.Unmarshal(in.Bytes(), &r); err != nil {
			return r, err
		}
		if r.Type == "error" {
			return r, errors.New(r.Error)
		}
		return r, nil
	}
	if _, err := exchange(Message{Type: "hello", Protocol: Protocol, Version: version}); err != nil {
		return Message{}, err
	}
	return exchange(Message{Type: kind})
}
