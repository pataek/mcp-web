package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/pataek/mcp-web/internal/config"
)

const (
	maxResponseSize = 5 << 20 // 5 MiB
	maxRedirects    = 5
	requestTimeout  = 20 * time.Second
)

// errRedirectLoop signals too many / looping redirects.
var errRedirectLoop = errors.New("redirect loop detected (stopped after 5 redirects)")

// Response is the result of a fetch.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	FinalURL   string
}

// Client fetches public web pages with SSRF protection, size/redirect limits,
// and proxy routing from the environment.
type Client struct {
	http *http.Client
}

// NewClient builds the fetch client. Outbound routing honors HTTP(S)_PROXY and
// NO_PROXY via http.ProxyFromEnvironment, so hosts listed in NO_PROXY are
// reached directly while everything else goes through the proxy.
func NewClient() *Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 10 * time.Second,
		// gzip is decompressed transparently because we do not set Accept-Encoding.
	}
	return &Client{
		http: &http.Client{
			Transport: transport,
			Timeout:   requestTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= maxRedirects {
					return errRedirectLoop
				}
				// Guard every redirect hop against SSRF (redirect to internal IP).
				return AssertPublicHost(req.Context(), req.URL.Hostname())
			},
		},
	}
}

// Fetch retrieves targetURL. Non-2xx is returned in Response (not an error) so
// callers can craft a clear message; transport/SSRF problems return an error.
func (c *Client) Fetch(ctx context.Context, targetURL string) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("bad URL: %w", err)
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return nil, fmt.Errorf("not a valid absolute http(s) URL")
	}
	if err := AssertPublicHost(ctx, req.URL.Hostname()); err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", config.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		if isRedirectLoop(err) {
			return nil, errRedirectLoop
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if len(body) > maxResponseSize {
		body = body[:maxResponseSize]
	}

	return &Response{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Body:       body,
		FinalURL:   resp.Request.URL.String(),
	}, nil
}

func isRedirectLoop(err error) bool {
	return errors.Is(err, errRedirectLoop) ||
		strings.Contains(strings.ToLower(err.Error()), "stopped after")
}
