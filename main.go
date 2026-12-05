package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultAddress = "0.0.0.0:8080"
	serverVersion  = "0.1.0"
	defaultSessionIdleTimeout = 30 * time.Minute
)

var (
	verboseEnabled bool
	cliPrefix       string // positional argument 1: tool prefix (may be empty)
	cliPort         string // positional argument 2: port number (e.g., "8080")
)

type pingInput struct{}

// hostnameInput is the parameterless input accepted by the hostname tool.
type hostnameInput struct{}

// hostnameOutput identifies the server machine and its configured tool prefix.
type hostnameOutput struct {
	Hostname   string `json:"hostname" jsonschema:"Operating-system hostname of the server machine."`
	ToolPrefix string `json:"toolPrefix" jsonschema:"Configured prefix applied to every tool name; empty when disabled."`
}

// responseRecorder records the HTTP status emitted by a wrapped handler.
type responseRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader records status before forwarding the response header.
func (r *responseRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Write records an implicit successful status before forwarding the body.
func (r *responseRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(body)
}

// Flush forwards streaming flushes to the underlying response writer.
func (r *responseRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// newMCPServer constructs the server and registers its tools.
func newMCPServer(logger *log.Logger, prefix string, processManagers ...*processManager) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "zauberbesen",
		Version: serverVersion,
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        prefixedToolName(prefix, "ping"),
		Description: "Check that the Zauberbesen MCP server is responsive.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ pingInput) (*mcp.CallToolResult, any, error) {
		logger.Printf("tool=%s status=ok", prefixedToolName(prefix, "ping"))
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "pong"}}}, nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        prefixedToolName(prefix, "hostname"),
		Description: "Return the server machine hostname and configured tool prefix.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ hostnameInput) (*mcp.CallToolResult, hostnameOutput, error) {
		hostname, err := os.Hostname()
		if err != nil {
			return nil, hostnameOutput{}, err
		}
		logger.Printf("tool=%s status=ok", prefixedToolName(prefix, "hostname"))
		return nil, hostnameOutput{Hostname: hostname, ToolPrefix: prefix}, nil
	})

	registerFilesystemTools(server, prefix, logger)
	registerCommandTools(server, logger, prefix)
	if len(processManagers) > 0 && processManagers[0] != nil {
		registerProcessTools(server, processManagers[0], prefix)
	}

	return server
}

// prefixedToolName applies the configured machine prefix to a tool name.
func prefixedToolName(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "_" + name
}

// validateToolPrefix validates the prefix according to the same rules as before.
func validateToolPrefix(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	for i, ch := range p {
		if (ch >= 'a' && ch <= 'z') || (i > 0 && ch >= '0' && ch <= '9') || (i > 0 && ch == '_') {
			continue
		}
		return "", errors.New("ZAUBERBESEN_TOOL_PREFIX must begin with a lowercase letter and contain only lowercase letters, digits, and underscores")
	}
	return p, nil
}

// toolPrefix returns the validated optional machine label for tool names.
func toolPrefix() (string, error) {
	prefix := cliPrefix
	if prefix == "" {
		prefix = os.Getenv("ZAUBERBESEN_TOOL_PREFIX")
	}
	return validateToolPrefix(prefix)
}

// loggingMiddleware logs every completed HTTP invocation and response status when verbose mode is enabled.
func loggingMiddleware(logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		started := time.Now()
		recorder := &responseRecorder{ResponseWriter: w}
		logger.Printf("new connection from %s", request.RemoteAddr)
		next.ServeHTTP(recorder, request)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		logger.Printf("method=%s path=%s status=%d duration=%s", request.Method, request.URL.Path, status, time.Since(started).Round(time.Millisecond))
		if verboseEnabled {
			logger.Printf("--- request start ---")
			logger.Printf("method=%s path=%s", request.Method, request.URL.Path)
			for name, values := range request.Header {
				for _, v := range values {
					logger.Printf("header=%s:%s", name, v)
				}
			}
			logger.Printf("--- request end ---")
		}
	})
}

// isAllowedOrigin reports whether origin is an exact override or local web UI.
func isAllowedOrigin(origin, configuredOrigin string) bool {
	if origin == configuredOrigin && configuredOrigin != "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
		return false
	}
	host := parsed.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

// corsMiddleware permits MCP browser requests from any origin, reflecting the request Origin header when appropriate.
func corsMiddleware(allowedOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		responseOrigin := "*"
		if origin != "" {
			if allowedOrigin != "" {
				if origin == allowedOrigin {
					responseOrigin = origin
				} else {
					responseOrigin = "*"
				}
			} else {
				responseOrigin = origin
			}
		}
		w.Header().Set("Access-Control-Allow-Origin", responseOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type, Last-Event-ID, Mcp-Protocol-Version, Mcp-Session-Id")
		w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")
		w.Header().Set("Vary", "Origin")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// address returns the configured listen address.
func address() string {
	if cliPort != "" {
		return fmt.Sprintf("0.0.0.0:%s", cliPort)
	}
	if addr := os.Getenv("ZAUBERBESEN_ADDR"); addr != "" {
		return addr
	}
	return defaultAddress
}

// allowedOrigin returns the exact browser origin permitted to call the server.
func allowedOrigin() string {
	return os.Getenv("ZAUBERBESEN_ALLOWED_ORIGIN")
}

// sessionIdleTimeout returns the configured interactive-session inactivity limit.
func sessionIdleTimeout() (time.Duration, error) {
	configured := os.Getenv("ZAUBERBESEN_SESSION_IDLE_TIMEOUT")
	if configured == "" {
		return defaultSessionIdleTimeout, nil
	}
	duration, err := time.ParseDuration(configured)
	if err != nil || duration <= 0 {
		return 0, errors.New("ZAUBERBESEN_SESSION_IDLE_TIMEOUT must be a positive duration")
	}
	return duration, nil
}

// main starts the Streamable HTTP MCP server.
func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags)
	verboseEnabled = false

	args := os.Args[1:]
	if len(args) != 2 {
		logger.Fatalf("expected exactly two arguments: <prefix> <port>")
	}
	cliPrefix = args[0]
	cliPort = args[1]

	idleTimeout, err := sessionIdleTimeout()
	if err != nil {
		logger.Fatal(err)
	}
	prefix, err := toolPrefix()
	if err != nil {
		logger.Fatal(err)
	}
	processManager := newProcessManager(logger, idleTimeout)
	server := newMCPServer(logger, prefix, processManager)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)

	mux := http.NewServeMux()
	mux.Handle("/mcp", loggingMiddleware(logger, corsMiddleware(allowedOrigin(), handler)))

	listenAddress := address()
	logger.Printf("zauberbesen listening on http://%s/mcp", listenAddress)
	httpServer := &http.Server{Addr: listenAddress, Handler: mux}
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- httpServer.ListenAndServe() }()

	signalContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	select {
	case <-signalContext.Done():
		logger.Print("zauberbesen shutting down")
	case err = <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Printf("http server failed: %v", err)
		}
	}

	processManager.Close()
	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err = httpServer.Shutdown(shutdownContext); err != nil {
		logger.Printf("http shutdown failed: %v", err)
	}
}
