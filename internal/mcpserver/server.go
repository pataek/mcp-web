// Package mcpserver builds the MCP server and registers its tools.
package mcpserver

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pataek/mcp-web/internal/config"
	"github.com/pataek/mcp-web/internal/tools"
)

// Version is the reported server version.
const Version = "0.2.0"

// New constructs the MCP server with all tools registered.
//
// The same *mcp.Server may back many concurrent sessions; the SDK's streamable
// HTTP handler manages session lifecycle, so we build one server and reuse it.
func New(cfg config.Config) *mcp.Server {
	srv := mcp.NewServer(
		&mcp.Implementation{Name: "mcp-web", Title: "Web Search & Fetch", Version: Version},
		&mcp.ServerOptions{Instructions: instructions},
	)

	// Tools are registered in checkpoints 3 (web_search) and 4 (web_fetch).
	registerTools(srv, cfg)

	return srv
}

// registerTools wires up the tool handlers.
func registerTools(srv *mcp.Server, cfg config.Config) {
	tools.RegisterWebSearch(srv, cfg)
	tools.RegisterWebFetch(srv, cfg)
}
