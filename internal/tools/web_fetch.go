package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pataek/mcp-web/internal/config"
	"github.com/pataek/mcp-web/internal/fetch"
)

const (
	fetchDefaultLen = 20000
	fetchMaxLen     = 100000
	fetchMinLen     = 500
)

// FetchInput is the web_fetch argument set.
type FetchInput struct {
	URL       string `json:"url"`
	MaxLength int    `json:"max_length,omitempty"`
}

var fetchInputSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"url"},
	Properties: map[string]*jsonschema.Schema{
		"url": {
			Type:        "string",
			Format:      "uri",
			Description: "Public HTTP(S) URL to fetch. Private/LAN addresses are rejected.",
		},
		"max_length": {
			Type:        "integer",
			Description: "Max characters of markdown to return.",
			Minimum:     ptrFloat(fetchMinLen),
			Maximum:     ptrFloat(fetchMaxLen),
		},
	},
}

// RegisterWebFetch adds the web_fetch tool to the server.
func RegisterWebFetch(srv *mcp.Server, _ config.Config) {
	client := fetch.NewClient()
	cache := expirable.NewLRU[string, string](100, nil, time.Hour) // url -> full markdown

	readOnly, openWorld := true, true
	tool := &mcp.Tool{
		Name:        "web_fetch",
		Annotations: &mcp.ToolAnnotations{Title: "Fetch Web Page", ReadOnlyHint: readOnly, OpenWorldHint: &openWorld},
		Description: "Fetch a web page and return its main content as markdown (via Readability). " +
			"Use this after web_search to read a specific result, or to read any public URL " +
			"directly. Private, loopback, and link-local addresses are refused.",
		InputSchema: fetchInputSchema,
	}

	handler := func(ctx context.Context, _ *mcp.CallToolRequest, in FetchInput) (*mcp.CallToolResult, any, error) {
		maxLen := in.MaxLength
		if maxLen <= 0 {
			maxLen = fetchDefaultLen
		}

		if full, ok := cache.Get(in.URL); ok {
			return textResult(truncateMarkdown(full, maxLen)), nil, nil
		}

		resp, err := client.Fetch(ctx, in.URL)
		if err != nil {
			return errorResult(fetchErrorMessage(in.URL, err)), nil, nil
		}
		if resp.StatusCode >= 400 {
			return errorResult(httpErrorMessage(resp.StatusCode, resp.FinalURL)), nil, nil
		}

		// Render at full budget once; cache that, serve a truncated view.
		full := fetch.ToMarkdown(resp.Body, resp.FinalURL, fetchMaxLen)
		if strings.TrimSpace(full) == "" {
			return textResult("Page returned empty content."), nil, nil
		}
		if !isNoStore(resp.Header.Get("Cache-Control")) {
			cache.Add(in.URL, full)
		}
		return textResult(truncateMarkdown(full, maxLen)), nil, nil
	}

	mcp.AddTool(srv, tool, handler)
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func isNoStore(cacheControl string) bool {
	for _, d := range strings.Split(cacheControl, ",") {
		if strings.EqualFold(strings.TrimSpace(d), "no-store") {
			return true
		}
	}
	return false
}

// fetchErrorMessage turns transport/SSRF errors into a clear, actionable line so
// the model stops blindly retrying URLs.
func fetchErrorMessage(url string, err error) string {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "SSRF blocked"):
		return msg
	case strings.Contains(msg, "redirect loop") || strings.Contains(msg, "stopped after"):
		return fmt.Sprintf("Could not fetch %s: redirect loop (the site kept redirecting). Try a different URL.", url)
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline"):
		return fmt.Sprintf("Could not fetch %s: the request timed out.", url)
	default:
		return fmt.Sprintf("Could not fetch %s: %s", url, msg)
	}
}

func httpErrorMessage(status int, finalURL string) string {
	hint := ""
	switch status {
	case 401, 403:
		hint = " (the page is access-protected or blocked this client; it likely requires login or rejects automated access)"
	case 404:
		hint = " (page not found — the URL may be wrong; prefer a URL from web_search results)"
	case 429:
		hint = " (rate-limited — try again later or use a different source)"
	}
	return fmt.Sprintf("HTTP %d from %s%s", status, finalURL, hint)
}

func truncateMarkdown(md string, maxLen int) string {
	if len(md) <= maxLen {
		return md
	}
	const mark = "\n\n[…truncated]"
	budget := maxLen - len(mark)
	if budget < 0 {
		budget = maxLen
	}
	if cut := strings.LastIndex(md[:budget], "\n\n"); cut > 0 {
		return md[:cut] + mark
	}
	return md[:budget] + mark
}
