// Package mcpserver registers this service's MCP tools and wires them to
// whatever domain packages back them (a store, an external API client, ...).
//
// This file ships one example tool, "ping", purely to demonstrate the
// wiring pattern end to end (typed input/output structs, validation,
// logging, a human-readable text summary alongside the structured result).
// Delete it once real tools are added — it is not meant to ship.
package mcpserver

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// TODO: rename to this service's name and reset the version before first deploy.
	serverName    = "miranda-service-skeleton"
	serverVersion = "0.1.0"
)

// New builds and returns the MCP server with all tools registered. A nil
// logger falls back to slog.Default().
//
// Add real tools the same way "ping" is added below: define typed
// In/Out structs with jsonschema tags, write a handler that validates its
// input and returns both a human-readable mcp.TextContent summary and the
// structured Out value, then register it with mcp.AddTool.
func New(logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}

	server := mcp.NewServer(&mcp.Implementation{Name: serverName, Version: serverVersion}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name: "ping",
		Description: "Example tool: echoes back the given message along with the server's current UTC time. " +
			"Delete this once the service has real tools — it exists only to demonstrate the wiring pattern.",
	}, pingHandler(logger))

	return server
}

// --- ping (example tool) ---

type PingInput struct {
	Message string `json:"message" jsonschema:"Text to echo back."`
}

type PingOutput struct {
	Message string `json:"message"`
	Time    string `json:"time"`
}

func pingHandler(logger *slog.Logger) mcp.ToolHandlerFor[PingInput, PingOutput] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in PingInput) (*mcp.CallToolResult, PingOutput, error) {
		if strings.TrimSpace(in.Message) == "" {
			return nil, PingOutput{}, fmt.Errorf("ping: message must not be empty")
		}

		out := PingOutput{
			Message: in.Message,
			Time:    time.Now().UTC().Format(time.RFC3339),
		}

		logger.Info("ping", "message", in.Message)

		text := fmt.Sprintf("pong: %s (at %s)", out.Message, out.Time)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, out, nil
	}
}
