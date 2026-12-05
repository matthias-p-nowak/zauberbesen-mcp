package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestPingTool verifies the complete Streamable HTTP tool workflow.
func TestPingTool(t *testing.T) {
	var logs bytes.Buffer
	logger := log.New(&logs, "", 0)
	server := newMCPServer(logger, "")
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
	httpServer := httptest.NewServer(loggingMiddleware(logger, handler))
	t.Cleanup(httpServer.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.1.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "ping"})
	if err != nil {
		t.Fatalf("call ping: %v", err)
	}
	if len(result.Content) != 1 {
		t.Fatalf("content count = %d, want 1", len(result.Content))
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || text.Text != "pong" {
		t.Fatalf("content = %#v, want text pong", result.Content[0])
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close session: %v", err)
	}
	httpServer.Close()
	if !strings.Contains(logs.String(), "tool=ping status=ok") {
		t.Fatalf("logs do not contain tool status: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "method=POST") || !strings.Contains(logs.String(), "status=200") {
		t.Fatalf("logs do not contain HTTP invocation status: %s", logs.String())
	}
}

// TestHostnameAndPrefixedTools verifies identity output and uniform tool naming.
func TestHostnameAndPrefixedTools(t *testing.T) {
	logger := log.New(&bytes.Buffer{}, "", 0)
	manager := newProcessManager(logger, defaultSessionIdleTimeout)
	t.Cleanup(manager.Close)
	server := newMCPServer(logger, "tux", manager)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.1.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	wantNames := map[string]bool{
		"tux_ping": true, "tux_hostname": true, "tux_current_directory": true,
		"tux_list_files": true, "tux_grep": true, "tux_read_file": true,
		"tux_edit_file": true, "tux_write_file": true, "tux_write_lines": true,
		"tux_exec": true, "tux_shell": true, "tux_start_process": true,
		"tux_write_stdin": true, "tux_poll_process": true, "tux_terminate_process": true,
	}
	if len(listed.Tools) != len(wantNames) {
		t.Fatalf("tool count = %d, want %d", len(listed.Tools), len(wantNames))
	}
	for _, tool := range listed.Tools {
		if !wantNames[tool.Name] {
			t.Errorf("unexpected tool name %q", tool.Name)
		}
	}

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "tux_hostname"})
	if err != nil {
		t.Fatalf("call hostname: %v", err)
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("encode hostname output: %v", err)
	}
	var output hostnameOutput
	if err := json.Unmarshal(raw, &output); err != nil {
		t.Fatalf("decode hostname output: %v", err)
	}
	wantHostname, err := os.Hostname()
	if err != nil {
		t.Fatalf("read expected hostname: %v", err)
	}
	if output.Hostname != wantHostname || output.ToolPrefix != "tux" {
		t.Fatalf("hostname output = %#v, want hostname %q and prefix tux", output, wantHostname)
	}
}

// TestAddress verifies the documented default and positional argument handling.
func TestAddress(t *testing.T) {
	cliPort = ""
	if got := address(); got != defaultAddress {
		t.Fatalf("default address = %q, want %q", got, defaultAddress)
	}
	cliPort = "9090"
	if got := address(); got != "0.0.0.0:9090" {
		t.Fatalf("configured address = %q", got)
	}
}

// TestToolPrefix verifies optional prefix parsing and validation using positional argument.
func TestToolPrefix(t *testing.T) {
	tests := []struct {
		value   string
		want    string
		wantErr bool
	}{
		{value: "", want: ""},
		{value: "tux", want: "tux"},
		{value: "tux_2", want: "tux_2"},
		{value: "2tux", wantErr: true},
		{value: "Tux", wantErr: true},
		{value: "tux-box", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			cliPrefix = ""
			t.Setenv("ZAUBERBESEN_TOOL_PREFIX", test.value)
			got, err := toolPrefix()
			if (err != nil) != test.wantErr {
				t.Fatalf("toolPrefix() error = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("toolPrefix() = %q, want %q", got, test.want)
			}
		})
	}
}

// TestSessionIdleTimeout verifies the default and startup environment override.
func TestSessionIdleTimeout(t *testing.T) {
	t.Setenv("ZAUBERBESEN_SESSION_IDLE_TIMEOUT", "")
	if got, err := sessionIdleTimeout(); err != nil || got != defaultSessionIdleTimeout {
		t.Fatalf("default idle timeout = %s, %v", got, err)
	}
	t.Setenv("ZAUBERBESEN_SESSION_IDLE_TIMEOUT", "45m")
	if got, err := sessionIdleTimeout(); err != nil || got != 45*time.Minute {
		t.Fatalf("configured idle timeout = %s, %v", got, err)
	}
	t.Setenv("ZAUBERBESEN_SESSION_IDLE_TIMEOUT", "invalid")
	if _, err := sessionIdleTimeout(); err == nil {
		t.Fatal("invalid idle timeout did not fail")
	}
}

// TestCORSMiddleware verifies direct browser preflight handling.
func TestCORSMiddleware(t *testing.T) {
	const origin = "http://192.168.0.32:9931"
	request := httptest.NewRequest(http.MethodOptions, "http://127.0.0.1:8080/mcp", nil)
	request.Header.Set("Origin", origin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	recorder := httptest.NewRecorder()

	corsMiddleware("", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("preflight reached MCP handler")
	})).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Fatalf("allowed origin = %q, want %q", got, origin)
	}
	if got := recorder.Header().Get("Access-Control-Expose-Headers"); got != "Mcp-Session-Id" {
		t.Fatalf("exposed headers = %q", got)
	}
}

// TestAllowedOrigin verifies automatic local-origin detection and overrides.
func TestAllowedOrigin(t *testing.T) {
	tests := []struct {
		name       string
		origin     string
		configured string
		want       bool
	}{
		{name: "private IPv4", origin: "http://192.168.0.32:9931", want: true},
		{name: "loopback IPv4", origin: "http://127.0.0.1:9931", want: true},
		{name: "localhost", origin: "https://localhost:9931", want: true},
		{name: "public rejected", origin: "https://example.com", want: false},
		{name: "exact override", origin: "https://llama.lan", configured: "https://llama.lan", want: true},
		{name: "non-web scheme", origin: "file://192.168.0.32", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isAllowedOrigin(test.origin, test.configured); got != test.want {
				t.Fatalf("isAllowedOrigin(%q, %q) = %v, want %v", test.origin, test.configured, got, test.want)
			}
		})
	}
}

// TestCORSMiddlewareAcceptsAllOrigins verifies that any Origin header is reflected.
func TestCORSMiddlewareAcceptsAllOrigins(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/mcp", nil)
	request.Header.Set("Origin", "http://untrusted.example")
	recorder := httptest.NewRecorder()
	reached := false

	corsMiddleware("", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusAccepted)
	})).ServeHTTP(recorder, request)

	if !reached || recorder.Code != http.StatusAccepted {
		t.Fatalf("downstream not reached or wrong status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "http://untrusted.example" && got != "*" {
		t.Fatalf("expected allowed origin to be reflected, got %q", got)
	}
}
