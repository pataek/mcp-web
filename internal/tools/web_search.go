// Package tools registers the MCP tool handlers.
package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pataek/mcp-web/internal/config"
	"github.com/pataek/mcp-web/internal/searxng"
)

// SearchInput is the web_search argument set.
type SearchInput struct {
	Query     string `json:"query"`
	Count     int    `json:"count,omitempty"`
	Freshness string `json:"freshness,omitempty"`
	Language  string `json:"language,omitempty"`
	Country   string `json:"country,omitempty"`
}

// SearchResult mirrors a single hit for structured output.
type SearchResult struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

// SearchOutput is the structured result (drives outputSchema / structuredContent).
type SearchOutput struct {
	Results []SearchResult `json:"results"`
}

func ptrFloat(f float64) *float64 { return &f }
func ptrInt(i int) *int           { return &i }

// searchInputSchema advertises the precise contract (constraints + enums) so
// clients and the SDK validate inputs before the handler runs.
var searchInputSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{"query"},
	Properties: map[string]*jsonschema.Schema{
		"query": {
			Type:        "string",
			Description: "Search query in natural language.",
			MinLength:   ptrInt(1),
			MaxLength:   ptrInt(400),
		},
		"count": {
			Type:        "integer",
			Description: "Number of results to return (1-10).",
			Minimum:     ptrFloat(1),
			Maximum:     ptrFloat(10),
		},
		"freshness": {
			Type:        "string",
			Description: "Time filter: pd=day, pw=week, pm=month, py=year.",
			Enum:        []any{"pd", "pw", "pm", "py"},
		},
		"language": {
			Type:        "string",
			Description: "ISO language tag, e.g. 'en-US', 'ru-RU'.",
		},
		"country": {
			Type:        "string",
			Description: "2-letter country code, e.g. 'US', 'DE'; ignored if language is set.",
		},
	},
}

// RegisterWebSearch adds the web_search tool to the server.
func RegisterWebSearch(srv *mcp.Server, cfg config.Config) {
	client := searxng.New(cfg)
	cache := expirable.NewLRU[string, []searxng.Result](500, nil, 10*time.Minute)

	readOnly, openWorld := true, true
	tool := &mcp.Tool{
		Name:        "web_search",
		Annotations: &mcp.ToolAnnotations{Title: "Web Search", ReadOnlyHint: readOnly, OpenWorldHint: &openWorld},
		Description: "Search the internet via SearXNG and return a ranked list of results " +
			"(title, url, description) plus resource links you can fetch. Use this to find " +
			"current information, docs, or articles. Do not guess URLs; to read a result, " +
			"follow up with web_fetch.",
		InputSchema: searchInputSchema,
	}

	handler := func(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, SearchOutput, error) {
		count := in.Count
		if count <= 0 {
			count = 5
		}

		key := cacheKey(in.Query, count, in.Freshness, in.Language, in.Country)
		results, ok := cache.Get(key)
		if !ok {
			var err error
			results, err = client.Search(ctx, in.Query, searxng.Options{
				Count: count, Language: in.Language, Country: in.Country, Freshness: in.Freshness,
			})
			if err != nil {
				return errorResult(fmt.Sprintf("Search failed: %v", err)), SearchOutput{}, nil
			}
			if len(results) > 0 {
				cache.Add(key, results)
			}
		}

		out := SearchOutput{Results: make([]SearchResult, 0, len(results))}
		content := make([]mcp.Content, 0, len(results)+1)

		if len(results) == 0 {
			content = append(content, &mcp.TextContent{Text: "No results found."})
			return &mcp.CallToolResult{Content: content}, out, nil
		}

		var b strings.Builder
		for i, r := range results {
			out.Results = append(out.Results, SearchResult{Title: r.Title, URL: r.URL, Description: r.Description})
			fmt.Fprintf(&b, "[%d] %s\n%s\n%s\n\n", i+1, r.Title, r.Description, r.URL)
			content = append(content, &mcp.ResourceLink{
				URI:         r.URL,
				Name:        r.Title,
				Title:       r.Title,
				Description: r.Description,
				MIMEType:    "text/html",
			})
		}
		// Prepend the human-readable text block before the resource links.
		text := &mcp.TextContent{Text: strings.TrimRight(b.String(), "\n")}
		content = append([]mcp.Content{text}, content...)

		return &mcp.CallToolResult{Content: content}, out, nil
	}

	mcp.AddTool(srv, tool, handler)
}

func cacheKey(query string, count int, freshness, language, country string) string {
	return strings.Join([]string{query, fmt.Sprint(count), freshness, language, country}, "\x00")
}

func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		IsError: true,
	}
}
