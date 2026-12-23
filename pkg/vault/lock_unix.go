//go:build !windows

package vault

import (
	"os"
	"syscall"
)

// lock waits for the sole lock on the file. Closing the file releases it.
func lock(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX) }
