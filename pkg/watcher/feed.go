package watcher

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"
)

// MinInterval is the shortest time between two timed reads of one pull request.
const MinInterval = 10 * time.Second

// Watch names one pull request that a client waits on, and the token that reads it. The watcher
// keeps the token in memory only.
type Watch struct {
	Kind     string `json:"kind"`     // the kind of forge, such as forgejo
	Base     string `json:"base"`     // the base address of the forge
	Repo     string `json:"repo"`     // owner/name
	PR       int    `json:"pr"`       // the number of the pull request
	Token    string `json:"token"`    // the token of the client
	Interval int    `json:"interval"` // the seconds between two reads that the client asks for
}

func (w Watch) valid() bool { return w.Kind != "" && w.Base != "" && w.Repo != "" && w.PR > 0 }

// key is the same for two watches that can share one read. It holds a hash of the token, so two
// tokens never share an answer.
func (w Watch) key() string {
	return fmt.Sprintf("%s|%s|%s|%d|%x", w.Kind, w.Base, w.Repo, w.PR, sha256.Sum256([]byte(w.Token)))
}

// Reader reads the state of one pull request from the forge, as JSON.
type Reader func(ctx context.Context, w Watch) (json.RawMessage, error)

// feed is one shared read and the clients that wait for it.
type feed struct {
	watch Watch
	wake  chan struct{}
	subs  map[chan Message]time.Duration
	last  *Message
	// fresh holds each client with no answer yet. Its first one comes from a read that starts
	// after it asked, so it never gets a state from before.
	fresh map[chan Message]bool
	// due is the time of the next planned read, and reading is true while a read runs.
	due     time.Time
	reading bool
}

// subscribe adds a client to the feed of w, and makes the feed when it is new. The channel gets
// each change. It holds the newest one only, so a stopped client never holds up a read.
func (s *Server) subscribe(ctx context.Context, w Watch) (chan Message, func()) {
	every := max(time.Duration(w.Interval)*time.Second, s.minInterval)
	ch := make(chan Message, 1)
	key := w.key()
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.feeds[key]
	if f == nil {
		f = &feed{watch: w, wake: make(chan struct{}, 1), subs: map[chan Message]time.Duration{}, fresh: map[chan Message]bool{}}
		s.feeds[key] = f
		s.reads.Go(func() { s.run(ctx, key, f) })
	}
	f.subs[ch], f.fresh[ch] = every, true
	wake(f.wake)
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(f.subs, ch)
		delete(f.fresh, ch)
		wake(f.wake)
	}
}

func wake(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// run reads for one feed until no client waits or ctx ends. The clients share each read, at the
// shortest interval that one of them asked for.
func (s *Server) run(ctx context.Context, key string, f *feed) {
	var read time.Time
	for {
		s.mu.Lock()
		if len(f.subs) == 0 {
			delete(s.feeds, key)
			s.mu.Unlock()
			return
		}
		every := time.Duration(0)
		for _, d := range f.subs {
			if every == 0 || d < every {
				every = d
			}
		}
		asked := len(f.fresh) > 0
		if !read.IsZero() {
			f.due = read.Add(every)
		}
		// A read that is due now still waits for a forge that asked for a slow-down.
		hold := time.Until(s.after(f.watch.Base, time.Time{}))
		s.mu.Unlock()

		if hold > 0 {
			select {
			case <-ctx.Done():
				return
			case <-f.wake:
			case <-time.After(hold):
			}
			continue
		}

		// A new client is a request for a read now.
		if wait := every - time.Since(read); !asked && !read.IsZero() && wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-f.wake:
			case <-time.After(wait):
			}
			// A new client or a gone one can change the interval.
			if time.Since(read) < every {
				continue
			}
		}
		s.mu.Lock()
		waiting := maps.Clone(f.fresh)
		f.reading = true
		s.mu.Unlock()
		read = time.Now()
		m := s.read(ctx, f.watch)
		s.mu.Lock()
		f.reading, f.due = false, read.Add(every)
		s.mu.Unlock()
		s.publish(f, m, waiting)
		if ctx.Err() != nil {
			return
		}
	}
}

func (s *Server) read(ctx context.Context, w Watch) Message {
	if s.Reader == nil {
		return Message{Type: "error", Error: "this watcher cannot read a forge yet"}
	}
	body, err := s.Reader(ctx, w)
	if err == nil && !json.Valid(body) {
		err = errors.New("the read gave no JSON")
	}
	if err != nil {
		text := err.Error()
		if w.Token != "" {
			text = strings.ReplaceAll(text, w.Token, "***")
		}
		return Message{Type: "error", PR: w.PR, Error: text}
	}
	return Message{Type: "snapshot", PR: w.PR, Snapshot: body}
}

// publish sends m to each client that waited for this read, and to the others when m differs
// from the answer before.
func (s *Server) publish(f *feed, m Message, waiting map[chan Message]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	same := f.last != nil && f.last.Type == m.Type && f.last.Error == m.Error && bytes.Equal(f.last.Snapshot, m.Snapshot)
	f.last = &m
	for ch := range f.subs {
		switch {
		case waiting[ch]:
			delete(f.fresh, ch)
		// A client that asked during this read gets the next one.
		case same || f.fresh[ch]:
			continue
		}
		// Drop the answer that the client did not take. Only publish sends, and it holds the
		// lock.
		select {
		case <-ch:
		default:
		}
		ch <- m
	}
}
