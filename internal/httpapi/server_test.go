package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOriginGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	cases := []struct {
		name    string
		allowed []string
		origin  string
		want    int
	}{
		{"empty allowlist allows any", nil, "http://evil", http.StatusOK},
		{"no origin passes", []string{"http://ok"}, "", http.StatusOK},
		{"allowed origin passes", []string{"http://ok"}, "http://ok", http.StatusOK},
		{"disallowed origin blocked", []string{"http://ok"}, "http://evil", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := originGuard(tc.allowed, ok)
			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
