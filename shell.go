package main

import "runtime"

// shellSpec returns the executable and arguments used to run a command string.
// Unix uses Bash with a login shell; Windows uses cmd.exe, since Bash is not
// guaranteed to be installed and login-shell semantics differ.
func shellSpec(command string) (name string, args []string) {
	if runtime.GOOS == "windows" {
		return "cmd.exe", []string{"/c", command}
	}
	return "bash", []string{"-lc", command}
}
