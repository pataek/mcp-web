package fetch

import (
	"strings"
	"testing"
)

func TestToMarkdown_Article(t *testing.T) {
	html := `<!DOCTYPE html><html><head><title>My Title</title>
		<meta name="description" content="meta desc"></head>
		<body><article><h1>Heading</h1>
		<p>This is the first paragraph with enough text to be considered readable content by the extractor algorithm.</p>
		<p>Second paragraph also has a fair amount of words so readability keeps it in the output.</p>
		</article></body></html>`
	md := ToMarkdown([]byte(html), "https://example.com/post", 20000)

	if !strings.Contains(md, "Source: https://example.com/post") {
		t.Errorf("missing Source line:\n%s", md)
	}
	if !strings.Contains(md, "first paragraph") {
		t.Errorf("missing article body:\n%s", md)
	}
	if !strings.Contains(md, "# ") {
		t.Errorf("missing markdown heading:\n%s", md)
	}
}

func TestToMarkdown_FallbackToMeta(t *testing.T) {
	// No real article body — extractor should fall back to title + meta desc.
	html := `<html><head><title>Shop Page</title>
		<meta property="og:description" content="A protected store page"></head>
		<body></body></html>`
	md := ToMarkdown([]byte(html), "https://shop.example/x", 20000)
	if !strings.Contains(md, "Shop Page") {
		t.Errorf("fallback missing title:\n%s", md)
	}
	if !strings.Contains(md, "A protected store page") {
		t.Errorf("fallback missing meta description:\n%s", md)
	}
}

func TestToMarkdown_EmptyHasNote(t *testing.T) {
	md := ToMarkdown([]byte(`<html><head></head><body></body></html>`), "https://x.example/", 20000)
	if !strings.Contains(strings.ToLower(md), "no readable content") {
		t.Errorf("expected no-content note, got:\n%s", md)
	}
}

func TestExtractMeta(t *testing.T) {
	html := `<html><head><title>  Spaced Title  </title>
		<meta name="Description" content="hello"></head><body></body></html>`
	title, desc := extractMeta([]byte(html))
	if title != "Spaced Title" {
		t.Errorf("title = %q, want %q", title, "Spaced Title")
	}
	if desc != "hello" {
		t.Errorf("desc = %q, want %q", desc, "hello")
	}
}

func TestTruncateByParagraphs(t *testing.T) {
	text := "para one\n\npara two\n\npara three that is long"
	out := truncateByParagraphs(text, 20)
	if len(out) > 20+len("\n\n[…truncated]") {
		t.Errorf("output longer than budget: %d\n%s", len(out), out)
	}
	if !strings.HasSuffix(out, "[…truncated]") {
		t.Errorf("missing truncation marker: %q", out)
	}
	// Under budget → unchanged.
	if got := truncateByParagraphs("short", 100); got != "short" {
		t.Errorf("short text changed: %q", got)
	}
}
