package searxng

import (
	"net/url"
	"testing"
)

func testClient() *Client {
	return &Client{
		base:       "http://searxng:8080",
		engines:    []string{"google", "brave"},
		defaultLng: "en-US",
	}
}

func TestBuildSearchURL_Basic(t *testing.T) {
	got, err := testClient().buildSearchURL("hello world", Options{})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("q") != "hello world" {
		t.Errorf("q = %q", q.Get("q"))
	}
	if q.Get("format") != "json" {
		t.Errorf("format = %q", q.Get("format"))
	}
	if q.Get("categories") != "general" {
		t.Errorf("categories = %q", q.Get("categories"))
	}
	if q.Get("engines") != "google,brave" {
		t.Errorf("engines = %q", q.Get("engines"))
	}
	if q.Get("language") != "en-US" {
		t.Errorf("default language = %q, want en-US", q.Get("language"))
	}
}

func TestBuildSearchURL_FreshnessMapping(t *testing.T) {
	cases := map[string]string{"pd": "day", "pw": "week", "pm": "month", "py": "year"}
	for in, want := range cases {
		got, _ := testClient().buildSearchURL("x", Options{Freshness: in})
		u, _ := url.Parse(got)
		if tr := u.Query().Get("time_range"); tr != want {
			t.Errorf("freshness %q → time_range %q, want %q", in, tr, want)
		}
	}
	// Invalid freshness → no time_range param.
	got, _ := testClient().buildSearchURL("x", Options{Freshness: "bogus"})
	u, _ := url.Parse(got)
	if u.Query().Has("time_range") {
		t.Errorf("bogus freshness should not set time_range: %s", got)
	}
}

func TestBuildSearchURL_LanguageOverridesCountry(t *testing.T) {
	got, _ := testClient().buildSearchURL("x", Options{Language: "ru-RU", Country: "DE"})
	u, _ := url.Parse(got)
	if u.Query().Get("language") != "ru-RU" {
		t.Errorf("explicit language should win: %q", u.Query().Get("language"))
	}
}

func TestBuildSearchURL_CountryFallback(t *testing.T) {
	c := testClient()
	c.defaultLng = "" // no default → country kicks in
	got, _ := c.buildSearchURL("x", Options{Country: "de"})
	u, _ := url.Parse(got)
	if lang := u.Query().Get("language"); lang != "en-DE" {
		t.Errorf("country fallback language = %q, want en-DE", lang)
	}
}

func TestFreshnessValid(t *testing.T) {
	for _, ok := range []string{"", "pd", "pw", "pm", "py", "PD"} {
		if !FreshnessValid(ok) {
			t.Errorf("FreshnessValid(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"bogus", "p", "day"} {
		if FreshnessValid(bad) {
			t.Errorf("FreshnessValid(%q) = true, want false", bad)
		}
	}
}
