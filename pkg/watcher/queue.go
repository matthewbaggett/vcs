package watcher

// The queue is the list of the reads that the watcher plans to make, with one item for each feed.
// docs/Plans/watcher.md, "The queue and the tick", gives the rules. The items live in memory. A
// client that waits connects again after a restart, and so plans its read again.

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Planned is one item of the queue. It holds no token.
type Planned struct {
	Base    string `json:"base"`
	Repo    string `json:"repo"`
	PR      int    `json:"pr"`
	Due     string `json:"due"` // the time of the next read, or "now" while a read runs
	Clients int    `json:"clients"`
}

// queue lists the planned reads, with the next one first. The caller holds s.mu.
func (s *Server) queue() []Planned {
	var out []Planned
	for _, f := range s.feeds {
		if len(f.subs) == 0 {
			continue
		}
		due := "now"
		if t := s.after(f.watch.Base, f.due); !f.reading && t.After(time.Now()) {
			due = t.UTC().Format(time.RFC3339)
		}
		base := f.watch.Base
		if u, err := url.Parse(base); err == nil && u.User != nil {
			u.User = nil
			base = u.String()
		}
		out = append(out, Planned{Base: base, Repo: f.watch.Repo, PR: f.watch.PR, Due: due, Clients: len(f.subs)})
	}
	slices.SortFunc(out, func(a, b Planned) int {
		// "now" comes before each time.
		return cmp.Or(cmp.Compare(dueKey(a.Due), dueKey(b.Due)), cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.PR, b.PR))
	})
	return out
}

func dueKey(due string) string {
	if due == "now" {
		return ""
	}
	return due
}

// forgeHost is the host that a slow-down counts for. GitHub serves its API from api.github.com.
func forgeHost(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Host), "api.")
}

// after gives t, or the end of the slow-down of the forge at base when that is later. The caller
// holds s.mu.
func (s *Server) after(base string, t time.Time) time.Time {
	if hold := s.holds[forgeHost(base)]; hold.After(t) {
		return hold
	}
	return t
}

// The limits of a slow-down.
const (
	defaultHold = time.Minute
	maxHold     = time.Hour
)

// slowDown reads how long a forge asks its caller to wait. Zero means that it does not ask.
func slowDown(res *http.Response, now time.Time) time.Duration {
	spent := res.Header.Get("X-RateLimit-Remaining") == "0"
	retry := res.Header.Get("Retry-After")
	switch {
	case res.StatusCode == http.StatusTooManyRequests:
	case res.StatusCode == http.StatusForbidden && (spent || retry != ""):
	default:
		return 0
	}
	wait := defaultHold
	if n, err := strconv.Atoi(retry); err == nil {
		wait = time.Duration(min(n, int(maxHold/time.Second))) * time.Second
	} else if at, err := http.ParseTime(retry); err == nil {
		wait = at.Sub(now)
	} else if n, err := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && spent {
		wait = time.Unix(n, 0).Sub(now)
	}
	return min(max(wait, time.Second), maxHold)
}

type observer struct {
	s    *Server
	next http.RoundTripper
}

// Observe notes each answer of next that asks the caller to slow down. The planned reads of that
// forge then wait. It holds no request of a client.
func (s *Server) Observe(next http.RoundTripper) http.RoundTripper { return observer{s, next} }

func (o observer) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := o.next.RoundTrip(req)
	if err != nil {
		return res, err
	}
	if wait := slowDown(res, time.Now()); wait > 0 {
		host, until := forgeHost(req.URL.String()), time.Now().Add(wait)
		o.s.mu.Lock()
		if until.After(o.s.holds[host]) {
			o.s.holds[host] = until
		}
		o.s.mu.Unlock()
	}
	return res, nil
}
