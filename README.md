# Zauberbesen MCP

A small Go MCP server for the llama.cpp web UI. It exposes Streamable HTTP at
`/mcp`.

Available tools:

| Tool | Description |
|------|-------------|
| `ping` | Simple health‑check to verify the server is responsive. |
| `hostname` | Returns the server hostname and any configured tool prefix. |
| `current_directory` | Shows the current working directory used for relative paths. |
| `list_files` | Lists files or directories (no application‑level path restriction; hidden entries are excluded unless `hidden: true` is passed). |
| `grep` | Searches file contents with a regex or literal text. Hidden entries are excluded unless `hidden: true` is passed. |
| `read_file` | Reads a file (or a line range) and returns its contents. |
| `edit_file` | Replaces a single exact‑match string in a file. |
| `write_file` | Creates or replaces a whole file with supplied content. |
| `write_lines` | Replaces a specific line range in a file. |
| `exec` | Executes a program directly (no shell). |
| `shell` | Runs a command string via the platform shell (`bash -lc` on Unix, `cmd /c` on Windows). |
| `start_process` | Starts a non‑PTY interactive process (exec or shell mode). |
| `write_stdin` | Sends data to an interactive process’s stdin (optionally closing it). |
| `poll_process` | Drains unread output and reports the status of an interactive session. |
| `terminate_process` | Terminates an interactive process and closes its session. |

Filesystem access is intentionally limited only by the container and the OS
user running Zauberbesen.

`exec` launches a program directly. `shell` passes a command string to the
platform shell (`bash -lc` on Unix, `cmd /c` on Windows). Both support an
optional working directory, one‑shot stdin,
timeout override, and progress notifications, and return stdout, stderr, and
exit code separately.

Interactive process tools provide non‑PTY sessions for servers, REPLs, and
line‑oriented prompts. Sessions expire after 30 minutes without polling or
input; this idle timeout is fixed.

## Run

Run the server with two required positional arguments, prefix and port:

```sh
go run . "" 8080
```

This starts an unprefixed server on `0.0.0.0:8080`. Add
`http://127.0.0.1:8080/mcp` as an MCP server in the UI, or use the server's
network address when connecting remotely. All browser origins are accepted.
Server configuration uses no environment variables.

**Note:** The `llama.cpp` web UI must be started with the `--ui-agent` flag so it can communicate with the Zauberbesen MCP server.

For clients connected to several machines, supply a stable tool prefix:

```sh
go run . tux 8080
```

This exposes names such as `tux_hostname` and `tux_exec`. The prefix must begin
with a lowercase letter and contain only lowercase letters, digits, and
underscores. Without it, the names in the list above remain unchanged.

## Verify

```sh
go test ./...
```