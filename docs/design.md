# Design

## MCP transport

Zauberbesen is a Go MCP server using Streamable HTTP. The MCP endpoint is
`/mcp`, matching the default HTTP transport selected by the llama.cpp web UI.
Legacy HTTP+SSE is not supported.

The Go module path is `github.com/matthias-p-nowak/zauberbesen-mcp`.

## Initial tool

The server exposes a parameterless `ping` tool. A successful call returns the
text `pong`.

## Remote machine identity and tool names

The server exposes a parameterless `hostname` tool. It returns the hostname
reported by the operating system together with the configured tool prefix.

The tool prefix is supplied as the first positional command‑line argument.
When set to `tux`, every registered tool name is prefixed with `tux_`,
including `tux_hostname` and `tux_exec`. When the argument is an empty string,
all existing names remain unchanged.

The prefix must begin with a lowercase ASCII letter and contain only lowercase
ASCII letters, digits, and underscores. Invalid values prevent server startup.
The prefix is deliberately configured rather than derived from the hostname so
that tool names remain stable when hostnames change.

## Operation

The server requires two positional arguments: `<prefix> <port>`. It binds to
`0.0.0.0:<port>`; an empty prefix disables tool prefixing. Server configuration
is not read from environment variables. Child commands still inherit the
server process environment. Each completed HTTP request is logged to standard
output with its method, path, and response status.

All browser origins are permitted. The server reflects a supplied `Origin`
header and uses `*` when it is absent, handles CORS preflight requests, and
permits the headers used by MCP Streamable HTTP.

## Filesystem tools

Zauberbesen applies no path allowlist or application‑level permission checks.
Filesystem access is limited only by the container environment and the OS user
running the server.

The server provides these tools:

- `current_directory()` returns the server process's current working directory.
  Relative filesystem paths and omitted command working directories resolve
  from this directory.
- `list_files(path, recursive?, limit?, hidden?)` lists one directory level by default
  or walks recursively when requested. Hidden entries (names starting with `.`) are
  excluded unless the optional `hidden` flag is set to `true` (default is `false`).
- `grep(pattern, path, glob?, fixed?, hidden?)` searches file contents. Hidden files
  and directories are excluded unless the optional `hidden` flag is set to `true`
  (default is `false`). `pattern` is a regular expression by default; `fixed: true`
  selects literal matching.
- `read_file(path, startLine?, endLine?)` reads a complete file or a 1‑based,
  inclusive line range and returns numbered lines.
- `edit_file(path, oldText, newText)` performs an exact replacement and fails
  unless `oldText` occurs exactly once.
- `write_file(path, content)` creates or replaces a complete file.
- `write_lines(path, startLine, endLine, newText)` replaces an existing,
  1‑based inclusive line range. Content outside the range and the file's final
  newline state are preserved. Insertions use `edit_file` instead.

## Synchronous command tools

Zauberbesen applies no executable allowlist, shell filtering, path restriction,
or other application‑level permission check. Commands inherit the permissions
and environment of the server process.

- `exec` launches an executable directly with an argument array.
- `shell` executes a command string through the platform shell
  (`bash -lc` on Unix, `cmd /c` on Windows).

Both tools accept an optional working directory, a one‑shot stdin string, a
caller‑overridable timeout, and an optional progress‑notification mode. Stdin
is closed after the supplied string is written. The default timeout is 300
seconds and there is no application‑level maximum. Cancelling the MCP request
cancels the command, including descendants retaining inherited I/O after the
direct process exits. Cancellation kills the process group and closes server
I/O endpoints so detached descendants cannot hold the request open.

The server logs command startup immediately. The final result reports stdout,
stderr, and exit code separately. Synchronous execution remains the default;
when progress mode is requested, the server also attempts MCP progress
notifications while retaining the same final result contract.

## Interactive process sessions

Non‑PTY interactive sessions support processes such as servers, REPLs, and
line‑oriented prompts. Full‑screen terminal applications are out of scope.

- `start_process` starts a session and returns its session ID. `mode: "exec"`
  accepts an executable and arguments; `mode: "shell"` accepts a command for
  the platform shell (`bash -lc` on Unix, `cmd /c` on Windows). Both modes accept an optional working directory.
- `write_stdin(sessionId, input, close?)` writes input to a running session and
  may close stdin after the write so programs waiting for EOF can finish.
- `poll_process(sessionId)` returns unread stdout and stderr, process status,
  and the exit code once available. Returned output is drained.
- `terminate_process(sessionId)` stops the process and closes its session.

A running session expires after a fixed 30 minutes without `poll_process` or
`write_stdin`.
Zauberbesen also terminates sessions during server shutdown.

Each session keeps separate 64 KiB ring buffers for unread stdout and stderr.
The newest output is retained; a poll reports `droppedBytes` when older unread
data was overwritten. Incomplete UTF-8 characters are retained between polls;
at process completion, remaining invalid bytes are returned as `�`.
UTF-8 conversion stays within the output cap and retains unread bytes for the
next poll.

## Output limits

Ordinary textual tool results are limited to 64 KiB, with no caller override.
Truncated results report `truncated: true`. The command limit applies
separately to stdout and stderr. Truncated file listings and grep results also
report how many entries or matches were omitted.
