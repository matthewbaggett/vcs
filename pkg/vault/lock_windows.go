package vault

import (
	"errors"
	"io/fs"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// lock waits for the sole lock on the file. Closing the file releases it.
func lock(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &windows.Overlapped{})
}

// syncDir does nothing: Windows cannot flush a directory this way.
func syncDir(string) {}

// Windows refuses to replace a file that a process reads, and to read a file during a replace.
// Each read is short, so both calls try again for a moment.
func again(f func() error) error {
	end := time.Now().Add(5 * time.Second)
	for wait := time.Millisecond; ; wait = min(2*wait, 20*time.Millisecond) {
		err := f()
		if err == nil || errors.Is(err, fs.ErrNotExist) || time.Now().After(end) {
			return err
		}
		time.Sleep(wait)
	}
}

func replace(from, to string) error { return again(func() error { return os.Rename(from, to) }) }

func readFile(path string) (data []byte, err error) {
	err = again(func() error {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}
