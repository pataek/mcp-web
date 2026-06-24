package tools

import (
	"strings"
	"testing"
)

func TestIsNoStore(t *testing.T) {
	yes := []string{"no-store", "No-Store", "max-age=0, no-store", " no-store ", "private, no-store, must-revalidate"}
	for _, cc := range yes {
		if !isNoStore(cc) {
			t.Errorf("isNoStore(%q) = false, want true", cc)
		}
	}
	no := []string{"", "no-cache", "max-age=600", "public"}
	for _, cc := range no {
		if isNoStore(cc) {
			t.Errorf("isNoStore(%q) = true, want false", cc)
		}
	}
}

func TestTruncateMarkdown(t *testing.T) {
	if got := truncateMarkdown("short", 100); got != "short" {
		t.Errorf("short changed: %q", got)
	}
	long := "alpha\n\nbeta\n\ngamma delta epsilon"
	out := truncateMarkdown(long, 12)
	if !strings.HasSuffix(out, "[…truncated]") {
		t.Errorf("missing marker: %q", out)
	}
	if strings.Contains(out, "gamma") {
		t.Errorf("did not truncate tail: %q", out)
	}
}

func TestHTTPErrorMessage(t *testing.T) {
	cases := map[int]string{401: "access-protected", 403: "access-protected", 404: "not found", 429: "rate-limited"}
	for status, want := range cases {
		msg := httpErrorMessage(status, "https://x/")
		if !strings.Contains(msg, want) {
			t.Errorf("httpErrorMessage(%d) = %q, want substring %q", status, msg, want)
		}
		if !strings.Contains(msg, "https://x/") {
			t.Errorf("httpErrorMessage(%d) missing url: %q", status, msg)
		}
	}
}

func TestCacheKey_Distinct(t *testing.T) {
	a := cacheKey("q", 5, "", "", "")
	b := cacheKey("q", 10, "", "", "")
	c := cacheKey("q", 5, "pd", "", "")
	if a == b || a == c || b == c {
		t.Errorf("cache keys should differ: %q %q %q", a, b, c)
	}
	if a != cacheKey("q", 5, "", "", "") {
		t.Error("cache key not stable for same inputs")
	}
}
