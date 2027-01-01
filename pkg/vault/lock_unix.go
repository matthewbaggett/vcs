//go:build !windows

package vault

import (
	"os"
	"syscall"
)

// lock waits for the sole lock on the file. Closing the file releases it.
func lock(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX) }

// syncDir writes the names of a directory to the disk. Some file systems refuse it, and the
// new file is in place all the same.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

// A rename replaces a file that another process reads, so neither call needs a second try.
func replace(from, to string) error { return os.Rename(from, to) }

func readFile(path string) ([]byte, error) { return os.ReadFile(path) }
