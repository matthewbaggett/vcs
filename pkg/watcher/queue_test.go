//go:build !windows

package watcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func planned(t *testing.T, dir string) []Planned {
	t.Helper()
	m, err := Ask(context.Background(), dir, "v1", "status")
	if err != nil {
		t.Fatal(err)
	}
	return m.Queue
}

func TestStatusShowsTheQueue(t *testing.T) {
	_, dir, _ := watching(t, map[string]string{"a": "pending"})
	if q := planned(t, dir); len(q) != 0 {
		t.Fatalf("with no client: %v", q)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	one, two := follow(ctx, t, dir, "a"), follow(ctx, t, dir, "a")
	<-one
	<-two
	// Two clients of one token share one item.
	deadline := time.Now().Add(5 * time.Second)
	for {
		q := planned(t, dir)
		if len(q) == 1 && q[0].Clients == 2 && q[0].Repo == "o/r" && q[0].PR == 7 && q[0].Base == "https://forge.example" && q[0].Due != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("queue: %+v", q)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	for len(planned(t, dir)) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the item stayed after its clients left")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A forge that asks for a slow-down gets no planned read until the time passes, also for a new
// client.
func TestAPlannedReadWaitsForASlowDown(t *testing.T) {
	forgeSite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer forgeSite.Close()
	f, dir, s := watching(t, map[string]string{"a": "pending"})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, forgeSite.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.Observe(http.DefaultTransport).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	s.mu.Lock()
	// The fake reads of this test name another host, so move the hold to it.
	s.holds["forge.example"] = s.holds[forgeHost(forgeSite.URL)]
	s.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := follow(ctx, t, dir, "a")
	select {
	case m := <-got:
		t.Fatalf("a read ran: %+v", m)
	case <-time.After(200 * time.Millisecond):
	}
	q := planned(t, dir)
	if f.count("a") != 0 || len(q) != 1 {
		t.Fatalf("reads %d, queue %+v", f.count("a"), q)
	}
	due, err := time.Parse(time.RFC3339, q[0].Due)
	if err != nil || time.Until(due) < 9*time.Minute {
		t.Errorf("due %q", q[0].Due)
	}
}

func TestSlowDown(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	reset := strconv.FormatInt(now.Add(5*time.Minute).Unix(), 10)
	for name, c := range map[string]struct {
		status int
		header map[string]string
		want   time.Duration
	}{
		"ok":           {http.StatusOK, map[string]string{"Retry-After": "30"}, 0},
		"refused":      {http.StatusForbidden, nil, 0},
		"no header":    {http.StatusTooManyRequests, nil, time.Minute},
		"seconds":      {http.StatusTooManyRequests, map[string]string{"Retry-After": "30"}, 30 * time.Second},
		"date":         {http.StatusTooManyRequests, map[string]string{"Retry-After": now.Add(time.Minute * 2).Format(http.TimeFormat)}, 2 * time.Minute},
		"spent":        {http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset}, 5 * time.Minute},
		"too long":     {http.StatusTooManyRequests, map[string]string{"Retry-After": "999999999999"}, time.Hour},
		"in the past":  {http.StatusTooManyRequests, map[string]string{"Retry-After": "-5"}, time.Second},
		"second limit": {http.StatusForbidden, map[string]string{"Retry-After": "60"}, time.Minute},
	} {
		res := &http.Response{StatusCode: c.status, Header: http.Header{}}
		for k, v := range c.header {
			res.Header.Set(k, v)
		}
		if got := slowDown(res, now); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if forgeHost("https://API.github.com/repos") != forgeHost("https://github.com") {
		t.Error("the API host of GitHub is another host")
	}
}
