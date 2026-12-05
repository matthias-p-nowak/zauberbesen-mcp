//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// setupCommandProcessAttr puts the child into its own process group so that
// killing the group can reach descendants started by shells and other wrappers.
func setupCommandProcessAttr(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessTree kills the process group led by pid. An already-exited group
// is reported as os.ErrProcessDone so callers can treat it as benign.
func killProcessTree(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if err != nil && errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}
