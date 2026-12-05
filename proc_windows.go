//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// setupCommandProcessAttr is a no-op on Windows, which has no POSIX process groups.
func setupCommandProcessAttr(command *exec.Cmd) {}

// killProcessTree kills the process and its descendants using taskkill. A
// missing process is reported as os.ErrProcessDone so callers can treat it as
// benign.
func killProcessTree(pid int) error {
	output, err := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid)).CombinedOutput()
	if err == nil {
		return nil
	}
	if strings.Contains(string(output), "not found") {
		return os.ErrProcessDone
	}
	return fmt.Errorf("taskkill: %s: %w", strings.TrimSpace(string(output)), err)
}
