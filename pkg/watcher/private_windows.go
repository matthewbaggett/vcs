//go:build windows

package watcher

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// private only tells whether path exists. The cache folder of a Windows user is already private.
func private(path string) error {
	_, err := os.Lstat(path)
	return err
}

// detach starts the program as a detached process, outside the process group of the caller.
func detach(cmd *exec.Cmd) {
	flags := uint32(windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
}

// tryLock takes the lock, or fails at once when another process holds it.
func tryLock(f *os.File) error {
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
}
