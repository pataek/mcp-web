// Package config reads runtime configuration from the environment.
// Parity with the previous Node implementation (src/config.js).
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// UserAgent is sent on outbound web_fetch requests. A real browser UA reduces
// trivial bot-blocking (403) on many sites.
const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Config holds all runtime settings.
type Config struct {
	Port           int
	AllowedOrigins []string

	SearxngURL      string
	SearxngEngines  []string
	SearxngLanguage string
	SearxngTimeout  time.Duration

	// Proxy is only read for the /health report; outbound routing is handled by
	// Go's http.ProxyFromEnvironment (which honors HTTP(S)_PROXY and NO_PROXY).
	Proxy string
}

// Load builds a Config from environment variables, applying defaults that match
// the previous implementation.
func Load() Config {
	return Config{
		Port:            envInt("PORT", 8080),
		AllowedOrigins:  envCSV("ALLOWED_ORIGINS"),
		SearxngURL:      strings.TrimRight(envStr("SEARXNG_URL", "http://searxng:8080"), "/"),
		SearxngEngines:  envCSVDefault("SEARXNG_ENGINES", "duckduckgo,brave,wikipedia,github"),
		SearxngLanguage: envStr("SEARXNG_LANGUAGE", "en-US"),
		SearxngTimeout:  time.Duration(envInt("SEARXNG_TIMEOUT_MS", 10000)) * time.Millisecond,
		Proxy:           firstNonEmpty(os.Getenv("HTTPS_PROXY"), os.Getenv("https_proxy"), os.Getenv("HTTP_PROXY"), os.Getenv("http_proxy")),
	}
}

func envStr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envCSV(key string) []string {
	return splitCSV(os.Getenv(key))
}

func envCSVDefault(key, def string) []string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		v = def
	}
	return splitCSV(v)
}

func splitCSV(s string) []string {
	out := make([]string, 0)
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
