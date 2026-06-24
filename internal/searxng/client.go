// Package searxng is a thin client for a SearXNG JSON search endpoint.
package searxng

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/pataek/mcp-web/internal/config"
)

// Result is a single search hit.
type Result struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

// Options tune a single search.
type Options struct {
	Count     int
	Language  string
	Country   string
	Freshness string // pd|pw|pm|py (mapped to SearXNG time_range)
}

var freshnessMap = map[string]string{
	"pd": "day",
	"pw": "week",
	"pm": "month",
	"py": "year",
}

// Client queries a SearXNG instance.
type Client struct {
	base       string
	engines    []string
	defaultLng string
	http       *http.Client
}

// New builds a Client. SearXNG is an internal service, so the HTTP client is
// deliberately proxy-free (Transport.Proxy == nil) regardless of *_PROXY env.
func New(cfg config.Config) *Client {
	return &Client{
		base:       cfg.SearxngURL,
		engines:    cfg.SearxngEngines,
		defaultLng: cfg.SearxngLanguage,
		http: &http.Client{
			Timeout:   cfg.SearxngTimeout,
			Transport: &http.Transport{Proxy: nil},
		},
	}
}

// buildSearchURL assembles the SearXNG request URL. Extracted for testability.
func (c *Client) buildSearchURL(query string, opts Options) (string, error) {
	u, err := url.Parse(c.base + "/search")
	if err != nil {
		return "", fmt.Errorf("bad SEARXNG_URL: %w", err)
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("format", "json")
	q.Set("categories", "general")
	if len(c.engines) > 0 {
		q.Set("engines", strings.Join(c.engines, ","))
	}

	lang := strings.TrimSpace(opts.Language)
	if lang == "" {
		lang = strings.TrimSpace(c.defaultLng)
	}
	if lang != "" {
		q.Set("language", lang)
	} else if cc := strings.ToUpper(strings.TrimSpace(opts.Country)); cc != "" && cc != "ALL" {
		q.Set("language", "en-"+cc)
	}

	if mapped, ok := freshnessMap[strings.ToLower(opts.Freshness)]; ok {
		q.Set("time_range", mapped)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Search runs a query and returns up to opts.Count results.
func (c *Client) Search(ctx context.Context, query string, opts Options) ([]Result, error) {
	reqURL, err := c.buildSearchURL(query, opts)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("searxng request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("searxng HTTP %d: %s", resp.StatusCode, snippet(body))
	}

	var payload struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("searxng bad JSON: %w", err)
	}

	count := opts.Count
	if count <= 0 {
		count = 5
	}
	out := make([]Result, 0, count)
	for _, r := range payload.Results {
		if len(out) >= count {
			break
		}
		out = append(out, Result{Title: r.Title, URL: r.URL, Description: r.Content})
	}
	return out, nil
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

// FreshnessValid reports whether f is an accepted freshness token (or empty).
func FreshnessValid(f string) bool {
	if f == "" {
		return true
	}
	_, ok := freshnessMap[strings.ToLower(f)]
	return ok
}
