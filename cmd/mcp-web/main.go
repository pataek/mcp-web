// Command mcp-web runs the MCP server (web_search + web_fetch) over streamable HTTP.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/pataek/mcp-web/internal/config"
	"github.com/pataek/mcp-web/internal/httpapi"
	"github.com/pataek/mcp-web/internal/mcpserver"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe /health on localhost and exit (for container HEALTHCHECK)")
	flag.Parse()
	if *healthcheck {
		os.Exit(runHealthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	cfg := config.Load()
	srv := mcpserver.New(cfg)
	handler := httpapi.NewHandler(cfg, srv)

	httpServer := &http.Server{
		Addr:              net.JoinHostPort("0.0.0.0", strconv.Itoa(cfg.Port)),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Graceful shutdown on SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("mcp-web listening", "addr", httpServer.Addr, "proxy", cfg.Proxy != "", "searxng", cfg.SearxngURL)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "err", err)
	}
}

// runHealthcheck probes the local /health endpoint. Used by the container
// HEALTHCHECK, since the distroless image has no shell or wget.
func runHealthcheck() int {
	port := config.Load().Port
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
