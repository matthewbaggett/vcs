package vault

import (
	"os"

	"golang.org/x/sys/windows"
)

// lock waits for the sole lock on the file. Closing the file releases it.
func lock(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &windows.Overlapped{})
}

// syncDir does nothing: Windows cannot flush a directory this way.
func syncDir(string) {}
