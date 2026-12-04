#!/usr/bin/env bash
# Optional tool name prefix (empty for none)
export ZAUBERBESEN_TOOL_PREFIX="docker"
# Start Zauberbesen MCP server with configured environment variables.
# Listen on all network interfaces (adjust port if needed).
# export ZAUBERBESEN_ADDR="0.0.0.0:8080"
# Allow CORS from the specific UI origin (change as required).
#export ZAUBERBESEN_ALLOWED_ORIGIN="http://192.168.0.32:9931"
# Execute the MCP binary located in the repository root.
exec "$(dirname "$0")/zauberbesen-mcp" "$@"
