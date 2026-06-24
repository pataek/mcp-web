package config

import (
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	for _, k := range []string{"PORT", "SEARXNG_URL", "SEARXNG_ENGINES", "SEARXNG_LANGUAGE", "SEARXNG_TIMEOUT_MS", "ALLOWED_ORIGINS", "HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy"} {
		t.Setenv(k, "")
	}
	c := Load()
	if c.Port != 8080 {
		t.Errorf("Port = %d, want 8080", c.Port)
	}
	if c.SearxngURL != "http://searxng:8080" {
		t.Errorf("SearxngURL = %q", c.SearxngURL)
	}
	if len(c.SearxngEngines) != 4 {
		t.Errorf("default engines = %v", c.SearxngEngines)
	}
	if c.SearxngTimeout != 10*time.Second {
		t.Errorf("timeout = %v, want 10s", c.SearxngTimeout)
	}
	if len(c.AllowedOrigins) != 0 {
		t.Errorf("AllowedOrigins should be empty, got %v", c.AllowedOrigins)
	}
}

func TestLoad_Overrides(t *testing.T) {
	t.Setenv("PORT", "3000")
	t.Setenv("SEARXNG_URL", "http://sx:9/") // trailing slash trimmed
	t.Setenv("SEARXNG_ENGINES", "google, brave , ,")
	t.Setenv("SEARXNG_TIMEOUT_MS", "2500")
	t.Setenv("ALLOWED_ORIGINS", "http://a, http://b")
	t.Setenv("HTTPS_PROXY", "http://proxy:3128")

	c := Load()
	if c.Port != 3000 {
		t.Errorf("Port = %d", c.Port)
	}
	if c.SearxngURL != "http://sx:9" {
		t.Errorf("SearxngURL = %q, want trailing slash trimmed", c.SearxngURL)
	}
	if len(c.SearxngEngines) != 2 || c.SearxngEngines[0] != "google" || c.SearxngEngines[1] != "brave" {
		t.Errorf("engines parsed wrong: %v", c.SearxngEngines)
	}
	if c.SearxngTimeout != 2500*time.Millisecond {
		t.Errorf("timeout = %v", c.SearxngTimeout)
	}
	if len(c.AllowedOrigins) != 2 {
		t.Errorf("origins = %v", c.AllowedOrigins)
	}
	if c.Proxy != "http://proxy:3128" {
		t.Errorf("Proxy = %q", c.Proxy)
	}
}
