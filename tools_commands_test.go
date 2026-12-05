package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestRunDirectCommand verifies arguments, stdin, cwd, and startup logging.
func TestRunDirectCommand(t *testing.T) {
	root := t.TempDir()
	var logs bytes.Buffer
	if runtime.GOOS == "windows" {
		// POSIX shell utilities do not exist on Windows; verify the plumbing with cmd.exe.
		result, err := runCommand(context.Background(), nil, log.New(&logs, "", 0), commandSpec{
			name:  "cmd.exe",
			args:  []string{"/c", "echo argument"},
			cwd:   root,
			stdin: "input",
		})
		if err != nil {
			t.Fatalf("run direct command: %v", err)
		}
		if !strings.Contains(result.Stdout, "argument") || result.ExitCode != 0 || result.TimedOut {
			t.Fatalf("direct result = %#v", result)
		}
		if !strings.Contains(logs.String(), "command_start") || !strings.Contains(logs.String(), "exit_code=0") {
			t.Fatalf("command lifecycle not logged: %s", logs.String())
		}
		return
	}
	result, err := runCommand(context.Background(), nil, log.New(&logs, "", 0), commandSpec{
		name:  "bash",
		args:  []string{"-c", `printf '%s|' "$1"; pwd; cat`, "direct", "argument"},
		cwd:   root,
		stdin: "input",
	})
	if err != nil {
		t.Fatalf("run direct command: %v", err)
	}
	wantPrefix := "argument|" + root + "\ninput"
	if result.Stdout != wantPrefix || result.Stderr != "" || result.ExitCode != 0 || result.TimedOut {
		t.Fatalf("direct result = %#v, want stdout %q", result, wantPrefix)
	}
	if !strings.Contains(logs.String(), "command_start") || !strings.Contains(logs.String(), "exit_code=0") {
		t.Fatalf("command lifecycle not logged: %s", logs.String())
	}
}

// TestRunShellCommand verifies separated streams and nonzero exit status.
func TestRunShellCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Windows uses cmd.exe: separated streams via redirects and exit /c codes.
		result, err := runCommand(context.Background(), nil, log.New(&bytes.Buffer{}, "", 0), commandSpec{
			name: "cmd.exe",
			args: []string{"/c", "echo out & echo err 1>&2 & exit 7"},
		})
		if err != nil {
			t.Fatalf("run shell command: %v", err)
		}
		if !strings.Contains(result.Stdout, "out") || !strings.Contains(result.Stderr, "err") || result.ExitCode != 7 || result.TimedOut {
			t.Fatalf("shell result = %#v", result)
		}
		return
	}
	result, err := runCommand(context.Background(), nil, log.New(&bytes.Buffer{}, "", 0), commandSpec{
		name: "bash",
		args: []string{"-lc", `printf out; printf err >&2; exit 7`},
	})
	if err != nil {
		t.Fatalf("run shell command: %v", err)
	}
	// A login shell may append host-configured logout control sequences.
	if !strings.HasPrefix(result.Stdout, "out") || result.Stderr != "err" || result.ExitCode != 7 || result.TimedOut {
		t.Fatalf("shell result = %#v", result)
	}
}

// TestShellSpec verifies the platform shell invocation and that it runs.
func TestShellSpec(t *testing.T) {
	name, args := shellSpec("echo ok")
	if runtime.GOOS == "windows" {
		if name != "cmd.exe" || len(args) != 2 || args[0] != "/c" || args[1] != "echo ok" {
			t.Fatalf("unexpected shell spec = %s %q", name, args)
		}
	} else {
		if name != "bash" || len(args) != 2 || args[0] != "-lc" || args[1] != "echo ok" {
			t.Fatalf("unexpected shell spec = %s %q", name, args)
		}
	}
	result, err := runCommand(context.Background(), nil, log.New(&bytes.Buffer{}, "", 0), commandSpec{name: name, args: args})
	if err != nil {
		t.Fatalf("run shell spec: %v", err)
	}
	if !strings.Contains(result.Stdout, "ok") || result.ExitCode != 0 {
		t.Fatalf("shell spec result = %#v", result)
	}
}

// TestRunCommandTruncatesStreams verifies independent 64 KiB stream limits.
func TestRunCommandTruncatesStreams(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX coreutils (head, tr)")
	}
	result, err := runCommand(context.Background(), nil, log.New(&bytes.Buffer{}, "", 0), commandSpec{
		name: "bash",
		args: []string{"-lc", `head -c 70000 /dev/zero | tr '\0' x; head -c 70000 /dev/zero | tr '\0' y >&2`},
	})
	if err != nil {
		t.Fatalf("run truncating command: %v", err)
	}
	if len(result.Stdout) != maxToolTextBytes || len(result.Stderr) != maxToolTextBytes || !result.StdoutTruncated || !result.StderrTruncated {
		t.Fatalf("truncated result = stdout:%d/%v stderr:%d/%v", len(result.Stdout), result.StdoutTruncated, len(result.Stderr), result.StderrTruncated)
	}
}

// TestCappedCommandBufferBoundsInvalidUTF8 verifies JSON-safe conversion stays capped.
func TestCappedCommandBufferBoundsInvalidUTF8(t *testing.T) {
	var output cappedCommandBuffer
	_, _ = output.Write(bytes.Repeat([]byte{0xff, 'a'}, maxToolTextBytes/2))
	text := output.String()
	if len(text) > maxToolTextBytes || !output.truncated {
		t.Fatalf("converted output = %d bytes, truncated:%v", len(text), output.truncated)
	}
}

// TestRunCommandTimeout verifies timeout termination and result reporting.
func TestRunCommandTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX coreutils (sleep)")
	}
	started := time.Now()
	result, err := runCommand(context.Background(), nil, log.New(&bytes.Buffer{}, "", 0), commandSpec{
		name: "bash", args: []string{"-lc", "sleep 10"}, timeoutSeconds: 1,
	})
	if err != nil {
		t.Fatalf("run timed command: %v", err)
	}
	if !result.TimedOut || result.ExitCode == 0 {
		t.Fatalf("timeout result = %#v", result)
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("timeout took %s", elapsed)
	}
}

// TestCommandTimeout verifies default, override, and invalid durations.
func TestCommandTimeout(t *testing.T) {
	if got, err := commandTimeout(0); err != nil || got != defaultCommandTimeout {
		t.Fatalf("default timeout = %s, %v", got, err)
	}
	if got, err := commandTimeout(2); err != nil || got != 2*time.Second {
		t.Fatalf("override timeout = %s, %v", got, err)
	}
	if _, err := commandTimeout(-1); err == nil {
		t.Fatal("negative timeout did not fail")
	}
}

// TestRunCommandStartFailure verifies missing executables are tool errors.
func TestRunCommandStartFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-executable")
	_, err := runCommand(context.Background(), nil, log.New(os.Stdout, "", 0), commandSpec{name: missing})
	if err == nil {
		t.Fatal("missing executable did not fail")
	}
}

// TestCommandDescendantCancellation checks deadlines and caller cancellation
// after a shell exits with a descendant retaining its stdout and stderr pipes.
func TestCommandDescendantCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX shell utilities")
	}
	for _, cancelParent := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancelParent=%t", cancelParent), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if cancelParent {
				timer := time.AfterFunc(200*time.Millisecond, cancel)
				defer timer.Stop()
			}
			started := time.Now()
			result, err := runCommand(ctx, nil, log.New(io.Discard, "", 0), commandSpec{
				name: "bash", args: []string{"-c", "printf ready; sleep 5 & exit 0"}, timeoutSeconds: 1,
			})
			if err != nil {
				t.Fatal(err)
			}
			if elapsed := time.Since(started); elapsed > 3*time.Second {
				t.Fatalf("cancellation took %s", elapsed)
			}
			if result.Stdout != "ready" || result.TimedOut == cancelParent {
				t.Fatalf("unexpected output: %#v", result)
			}
		})
	}
}

// TestCommandDetachedOutputDeadline checks that inherited descriptors cannot
// defeat the deadline even if their owner escapes the command's process group.
func TestCommandDetachedOutputDeadline(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux setsid")
	}
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid unavailable")
	}
	started := time.Now()
	result, err := runCommand(context.Background(), nil, log.New(io.Discard, "", 0), commandSpec{
		name: "bash", args: []string{"-c", "setsid sleep 4 & exit 0"}, timeoutSeconds: 1,
	})
	if err != nil || !result.TimedOut || time.Since(started) > 3*time.Second {
		t.Fatalf("deadline failed: elapsed=%s result=%#v error=%v", time.Since(started), result, err)
	}
}

// TestCommandCollectsDescendantOutput checks that normal descendant output is
// retained after the parent exits, without waiting for the command deadline.
func TestCommandCollectsDescendantOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX shell utilities")
	}
	result, err := runCommand(context.Background(), nil, log.New(io.Discard, "", 0), commandSpec{
		name: "bash", args: []string{"-c", "(sleep 0.1; printf child) & exit 0"}, timeoutSeconds: 2,
	})
	if err != nil || result.Stdout != "child" || result.TimedOut || result.ExitCode != 0 {
		t.Fatalf("unexpected output: %#v error=%v", result, err)
	}
}
