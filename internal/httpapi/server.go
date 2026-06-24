// Package httpapi wires the MCP streamable-HTTP transport and a health endpoint
// into a net/http server.
package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pataek/mcp-web/internal/config"
)

// NewHandler builds the top-level HTTP handler: /health and /mcp.
func NewHandler(cfg config.Config, srv *mcp.Server) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"proxy":  cfg.Proxy != "",
		})
	})

	// The SDK manages session lifecycle for streamable HTTP; one server backs
	// all sessions.
	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		nil,
	)
	mux.Handle("/mcp", originGuard(cfg.AllowedOrigins, mcpHandler))

	return mux
}

// originGuard rejects browser requests whose Origin is not allow-listed. It is
// not authentication (there is none) but protection against DNS-rebinding and
// stray LAN browsers. Empty allowlist or absent Origin (curl, MCP clients) pass.
func originGuard(allowed []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if len(allowed) > 0 && origin != "" && !slices.Contains(allowed, origin) {
			http.Error(w, `{"error":"Origin not allowed"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
