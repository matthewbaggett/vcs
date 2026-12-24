// Package timer keeps issue timers on this machine, for a forge that has none.
package timer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

// FileName is the file in the config directory that holds the timers and the records.
const FileName = "timers.json"

// ErrRunning means a timer already runs on the issue.
var ErrRunning = errors.New("a timer already runs on this issue")

// ErrNotRunning means no timer runs on the issue.
var ErrNotRunning = errors.New("no timer runs on this issue")

// Key names one issue on one host.
type Key struct {
	Host  string `json:"host"`
	Repo  string `json:"repo"` // owner/name
	Issue int    `json:"issue"`
}

// same compares two keys. A host and a repository name ignore case.
func (k Key) same(o Key) bool {
	return k.Issue == o.Issue && strings.EqualFold(k.Host, o.Host) && strings.EqualFold(k.Repo, o.Repo)
}

// Timer is one timer that runs.
type Timer struct {
	Key
	Started time.Time `json:"started"`
}

// Record is one stopped timer that no forge holds.
type Record struct {
	Key
	Started time.Time `json:"started"`
	Stopped time.Time `json:"stopped"`
	Seconds int64     `json:"seconds"`
}

type state struct {
	Running []Timer  `json:"running"`
	Records []Record `json:"records"`
}

func (s *state) find(k Key) int {
	for i, t := range s.Running {
		if t.same(k) {
			return i
		}
	}
	return -1
}

// Store is the timers of one config directory.
type Store struct{ Dir string }

// Path is the file of the store.
func (s Store) Path() string { return filepath.Join(s.Dir, FileName) }

// read loads the file. A missing file is an empty state. A damaged file is an error, so that
// no write replaces it.
func (s Store) read() (state, error) {
	var st state
	if s.Dir == "" {
		return st, nil
	}
	raw, err := os.ReadFile(s.Path())
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return st, fmt.Errorf("%s is damaged: %w", s.Path(), err)
	}
	return st, nil
}

// write puts the new file in place of the old one in one step.
func (s Store) write(st state) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	// CreateTemp makes a file that only the owner can read.
	f, err := os.CreateTemp(s.Dir, FileName+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(append(raw, '\n'))
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.Path())
}

// change reads the state, runs f, and writes the result. A lock keeps two processes apart.
// An error of f writes nothing.
func (s Store) change(f func(*state) error) error {
	if s.Dir == "" {
		return errors.New("vcs has no config directory for the timer")
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	lf, err := os.OpenFile(s.Path()+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lf.Close() }()
	if err := vault.Lock(lf); err != nil {
		return fmt.Errorf("cannot lock %s: %w", lf.Name(), err)
	}
	st, err := s.read()
	if err != nil {
		return err
	}
	if err := f(&st); err != nil {
		return err
	}
	return s.write(st)
}

// Running lists the timers that run, on every host.
func (s Store) Running() ([]Timer, error) {
	st, err := s.read()
	return st.Running, err
}

// Records lists the stopped timers that this machine keeps, of every host, oldest stop first.
func (s Store) Records() ([]Record, error) {
	st, err := s.read()
	return st.Records, err
}

// Start starts a timer. It returns ErrRunning when one runs on the issue.
func (s Store) Start(k Key, now time.Time) error {
	return s.change(func(st *state) error {
		if st.find(k) >= 0 {
			return ErrRunning
		}
		st.Running = append(st.Running, Timer{Key: k, Started: now.UTC()})
		return nil
	})
}

// Cancel drops a timer and keeps no record.
func (s Store) Cancel(k Key) error {
	return s.change(func(st *state) error {
		i := st.find(k)
		if i < 0 {
			return ErrNotRunning
		}
		st.Running = append(st.Running[:i], st.Running[i+1:]...)
		return nil
	})
}

// Stop ends a timer and returns the duration, which is one second or more. A nil send keeps a
// record on this machine. Otherwise send takes the seconds to a forge, and the store keeps no
// record. When send fails, the timer runs on.
func (s Store) Stop(k Key, now time.Time, send func(seconds int64) error) (Record, error) {
	var rec Record
	sent := false
	err := s.change(func(st *state) error {
		i := st.find(k)
		if i < 0 {
			return ErrNotRunning
		}
		t := st.Running[i]
		// A clock that moved back must not give a negative duration.
		rec = Record{Key: t.Key, Started: t.Started, Stopped: now.UTC(), Seconds: max(1, int64(now.Sub(t.Started)/time.Second))}
		if send == nil {
			st.Records = append(st.Records, rec)
		} else {
			if err := send(rec.Seconds); err != nil {
				return err
			}
			sent = true
		}
		st.Running = append(st.Running[:i], st.Running[i+1:]...)
		return nil
	})
	if err != nil && sent {
		err = fmt.Errorf("the time is logged, but the timer still runs. Run vcs stopwatch cancel, not stop: %w", err)
	}
	return rec, err
}
