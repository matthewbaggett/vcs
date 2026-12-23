package main

import "os/exec"

// detach does nothing: on Windows a child stays after its parent ends.
func detach(*exec.Cmd) {}
