//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach gives the update check its own session, so that it stays when the terminal closes.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
