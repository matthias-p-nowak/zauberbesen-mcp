package main

import (
	"bytes"
	"log"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// longRunningCommand returns a shell command that stays alive for roughly ten
// seconds on the host platform.
func longRunningCommand() string {
	if runtime.GOOS == "windows" {
		// ping is a built-in Windows command; -n 11 sleeps ~10 seconds.
		return "ping -n 11 127.0.0.1 > nul"
	}
	return "sleep 10"
}

// TestInteractiveShellSession verifies start, stdin, poll, and separated output.
func TestInteractiveShellSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX shell utilities (read, printf, redirects)")
	}
	manager := newProcessManager(log.New(&bytes.Buffer{}, "", 0), time.Minute)
	t.Cleanup(manager.Close)
	started, err := manager.Start(startProcessInput{
		Mode: "shell", Command: `read line; printf 'got:%s' "$line"; printf err >&2`,
	})
	if err != nil {
		t.Fatalf("start shell session: %v", err)
	}
	if started.Status != "running" || started.SessionID == "" {
		t.Fatalf("start result = %#v", started)
	}
	written, err := manager.WriteStdin(writeStdinInput{SessionID: started.SessionID, Input: "hello\n", Close: true})
	if err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	if written.Written != len("hello\n") {
		t.Fatalf("written bytes = %d", written.Written)
	}
	result := waitForProcessExit(t, manager, started.SessionID)
	if !strings.Contains(result.Stdout, "got:hello") || result.Stderr != "err" || result.ExitCode != 0 {
		t.Fatalf("shell session result = %#v", result)
	}

	drained, err := manager.Poll(started.SessionID)
	if err != nil {
		t.Fatalf("poll drained session: %v", err)
	}
	if drained.Stdout != "" || drained.Stderr != "" {
		t.Fatalf("poll did not drain output: %#v", drained)
	}
}

// TestInteractiveExecSession verifies direct mode and stdin closure.
func TestInteractiveExecSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX coreutils (cat)")
	}
	manager := newProcessManager(log.New(&bytes.Buffer{}, "", 0), time.Minute)
	t.Cleanup(manager.Close)
	started, err := manager.Start(startProcessInput{Mode: "exec", Executable: "cat"})
	if err != nil {
		t.Fatalf("start exec session: %v", err)
	}
	if _, err = manager.WriteStdin(writeStdinInput{SessionID: started.SessionID, Input: "payload", Close: true}); err != nil {
		t.Fatalf("write exec stdin: %v", err)
	}
	result := waitForProcessExit(t, manager, started.SessionID)
	if result.Stdout != "payload" || result.ExitCode != 0 {
		t.Fatalf("exec session result = %#v", result)
	}
}

// TestOutputRing verifies newest-data retention, dropped counts, and draining.
func TestOutputRing(t *testing.T) {
	var ring outputRing
	input := strings.Repeat("x", maxToolTextBytes) + "new"
	if _, err := ring.Write([]byte(input)); err != nil {
		t.Fatalf("write ring: %v", err)
	}
	output, dropped := ring.drain()
	if len(output) != maxToolTextBytes || !strings.HasSuffix(output, "new") || dropped != 3 {
		t.Fatalf("ring output = bytes:%d suffix:%v dropped:%d", len(output), strings.HasSuffix(output, "new"), dropped)
	}
	output, dropped = ring.drain()
	if output != "" || dropped != 0 {
		t.Fatalf("ring was not drained: %q, %d", output, dropped)
	}
}

// TestTerminateProcess verifies explicit process-group termination and removal.
func TestTerminateProcess(t *testing.T) {
	manager := newProcessManager(log.New(&bytes.Buffer{}, "", 0), time.Minute)
	t.Cleanup(manager.Close)
	started, err := manager.Start(startProcessInput{Mode: "shell", Command: longRunningCommand()})
	if err != nil {
		t.Fatalf("start process: %v", err)
	}
	result, err := manager.Terminate(started.SessionID)
	if err != nil {
		t.Fatalf("terminate process: %v", err)
	}
	if result.Status != "terminated" || result.ExitCode == 0 {
		t.Fatalf("terminate result = %#v", result)
	}
	if _, err = manager.Poll(started.SessionID); err == nil {
		t.Fatal("terminated session remained available")
	}
}

// TestProcessSessionExpiry verifies idle processes are killed and removed.
func TestProcessSessionExpiry(t *testing.T) {
	manager := newProcessManager(log.New(&bytes.Buffer{}, "", 0), 30*time.Millisecond)
	t.Cleanup(manager.Close)
	started, err := manager.Start(startProcessInput{Mode: "shell", Command: longRunningCommand()})
	if err != nil {
		t.Fatalf("start process: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, err = manager.Poll(started.SessionID); err != nil {
			return
		}
		// Poll resets activity, so leave enough time for the next interval to expire.
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatal("idle process session did not expire")
}

// TestInteractiveCommandValidation verifies mutually exclusive mode inputs.
func TestInteractiveCommandValidation(t *testing.T) {
	tests := []startProcessInput{
		{},
		{Mode: "exec"},
		{Mode: "exec", Executable: "true", Command: "true"},
		{Mode: "shell"},
		{Mode: "shell", Command: "true", Args: []string{"bad"}},
	}
	for _, input := range tests {
		if _, err := interactiveCommand(input); err == nil {
			t.Fatalf("invalid input accepted: %#v", input)
		}
	}
}

// waitForProcessExit polls until a process reaches its final state.
func waitForProcessExit(t *testing.T, manager *processManager, sessionID string) processPollOutput {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var combined processPollOutput
	for time.Now().Before(deadline) {
		result, err := manager.Poll(sessionID)
		if err != nil {
			t.Fatalf("poll process: %v", err)
		}
		combined.Stdout += result.Stdout
		combined.Stderr += result.Stderr
		combined.StdoutDroppedBytes += result.StdoutDroppedBytes
		combined.StderrDroppedBytes += result.StderrDroppedBytes
		combined.Status = result.Status
		combined.ExitCode = result.ExitCode
		if result.Status != "running" {
			return combined
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("process %s did not exit", sessionID)
	return processPollOutput{}
}

// TestOutputRingSplitUTF8 checks every byte split of multibyte characters.
func TestOutputRingSplitUTF8(t *testing.T) {
	for _, character := range []string{"é", "€", "😀"} {
		for split := 1; split < len(character); split++ {
			var ring outputRing
			_, _ = ring.Write([]byte("before" + character[:split]))
			first, dropped := ring.drain()
			if first != "before" || dropped != 0 {
				t.Fatalf("early output = %q dropped=%d", first, dropped)
			}
			_, _ = ring.Write([]byte(character[split:] + "after"))
			last, dropped := ring.drain()
			if last != character+"after" || dropped != 0 {
				t.Fatalf("completed output = %q dropped=%d", last, dropped)
			}
		}
	}
}

// TestOutputRingEOF checks final incomplete bytes and capped UTF-8 expansion
// without silently discarding bytes that did not fit in one poll.
func TestOutputRingEOF(t *testing.T) {
	var ring outputRing
	_, _ = ring.Write([]byte{0xe2, 0x82})
	if text, _ := ring.drain(); text != "" {
		t.Fatalf("partial character returned before EOF: %q", text)
	}
	ring.finish()
	if text, _ := ring.drain(); text != "��" {
		t.Fatalf("incomplete final character = %q", text)
	}
	var expanded outputRing
	_, _ = expanded.Write(bytes.Repeat([]byte{0xff}, maxToolTextBytes))
	expanded.finish()
	total := 0
	for {
		text, dropped := expanded.drain()
		if len(text) > maxToolTextBytes || !utf8.ValidString(text) || dropped != 0 {
			t.Fatalf("invalid poll: bytes=%d dropped=%d", len(text), dropped)
		}
		if text == "" {
			break
		}
		total += utf8.RuneCountInString(text)
	}
	if total != maxToolTextBytes {
		t.Fatalf("converted %d bytes, want %d", total, maxToolTextBytes)
	}
}

// TestInteractiveUTF8EOF verifies that the session manager flushes incomplete
// output when the process exits, including a subsequent empty poll.
func TestInteractiveUTF8EOF(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX printf")
	}
	manager := newProcessManager(log.New(&bytes.Buffer{}, "", 0), time.Minute)
	t.Cleanup(manager.Close)
	started, err := manager.Start(startProcessInput{Mode: "shell", Command: `printf '\303'`})
	if err != nil {
		t.Fatal(err)
	}
	result := waitForProcessExit(t, manager, started.SessionID)
	if result.Stdout != "�" || result.ExitCode != 0 {
		t.Fatalf("final output = %#v", result)
	}
	if next, err := manager.Poll(started.SessionID); err != nil || next.Stdout != "" {
		t.Fatalf("output not drained: %#v error=%v", next, err)
	}
}
