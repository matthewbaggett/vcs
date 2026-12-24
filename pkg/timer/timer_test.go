package timer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	t0 = time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	k  = Key{Host: "github.com", Repo: "o/r", Issue: 4}
)

func TestStartStopKeepsARecord(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "vcs")}
	if err := s.Start(k, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(Key{Host: "GitHub.com", Repo: "O/R", Issue: 4}, t0); !errors.Is(err, ErrRunning) {
		t.Errorf("second start: %v", err)
	}
	if ts, err := s.Running(); err != nil || len(ts) != 1 || !ts[0].Started.Equal(t0) {
		t.Fatalf("running: %+v %v", ts, err)
	}
	rec, err := s.Stop(k, t0.Add(90*time.Second), nil)
	if err != nil || rec.Seconds != 90 {
		t.Fatalf("stop: %+v %v", rec, err)
	}
	st, err := s.read()
	if err != nil || len(st.Running) != 0 || len(st.Records) != 1 || st.Records[0].Seconds != 90 {
		t.Errorf("state: %+v %v", st, err)
	}
	if info, err := os.Stat(s.Path()); err != nil || info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("mode: %v %v", info, err)
	}
}

func TestStopSends(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if err := s.Start(k, t0); err != nil {
		t.Fatal(err)
	}
	down := errors.New("down")
	if _, err := s.Stop(k, t0.Add(time.Hour), func(int64) error { return down }); !errors.Is(err, down) {
		t.Errorf("failed send: %v", err)
	}
	if ts, _ := s.Running(); len(ts) != 1 {
		t.Fatalf("a failed send must keep the timer: %+v", ts)
	}
	var sent int64
	// The clock moved back, so the duration is one second.
	if _, err := s.Stop(k, t0.Add(-time.Hour), func(n int64) error { sent = n; return nil }); err != nil || sent != 1 {
		t.Errorf("send: %d %v", sent, err)
	}
	if st, _ := s.read(); len(st.Running) != 0 || len(st.Records) != 0 {
		t.Errorf("state: %+v", st)
	}
}

func TestCancelAndErrors(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if err := s.Cancel(k); !errors.Is(err, ErrNotRunning) {
		t.Errorf("cancel none: %v", err)
	}
	if _, err := s.Stop(k, t0, nil); !errors.Is(err, ErrNotRunning) {
		t.Errorf("stop none: %v", err)
	}
	if err := s.Start(k, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(k); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.read(); len(st.Running) != 0 || len(st.Records) != 0 {
		t.Errorf("state: %+v", st)
	}
	if err := os.WriteFile(s.Path(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(k, t0); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("damaged: %v", err)
	}
	if raw, _ := os.ReadFile(s.Path()); string(raw) != "{" {
		t.Errorf("a damaged file was replaced: %q", raw)
	}
}

func TestNoDirectory(t *testing.T) {
	s := Store{}
	if ts, err := s.Running(); err != nil || ts != nil {
		t.Errorf("running: %v %v", ts, err)
	}
	if err := s.Start(k, t0); err == nil {
		t.Error("start wrote without a directory")
	}
}
