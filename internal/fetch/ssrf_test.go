package fetch

import (
	"context"
	"net/netip"
	"testing"
)

func TestIsBlockedIP(t *testing.T) {
	cases := []struct {
		ip      string
		blocked bool
	}{
		// blocked
		{"127.0.0.1", true},          // loopback
		{"127.5.5.5", true},          // loopback /8
		{"10.0.0.1", true},           // RFC1918
		{"172.16.0.1", true},         // RFC1918
		{"172.31.255.255", true},     // RFC1918 edge
		{"192.168.0.5", true},        // RFC1918
		{"169.254.1.1", true},        // link-local
		{"100.64.0.1", true},         // CGNAT
		{"100.127.255.255", true},    // CGNAT edge
		{"0.0.0.0", true},            // unspecified
		{"224.0.0.1", true},          // multicast
		{"::1", true},                // IPv6 loopback
		{"::", true},                 // IPv6 unspecified
		{"fe80::1", true},            // IPv6 link-local
		{"fc00::1", true},            // IPv6 ULA
		{"ff02::1", true},            // IPv6 multicast
		{"::ffff:192.168.0.1", true}, // IPv4-mapped private
		{"::ffff:127.0.0.1", true},   // IPv4-mapped loopback
		// allowed (public)
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"172.32.0.1", false},         // just outside RFC1918
		{"100.63.255.255", false},     // just below CGNAT
		{"100.128.0.0", false},        // just above CGNAT
		{"93.184.216.34", false},      // example.com
		{"2606:2800:220:1::1", false}, // public IPv6
		{"::ffff:8.8.8.8", false},     // IPv4-mapped public
	}
	for _, tc := range cases {
		ip, err := netip.ParseAddr(tc.ip)
		if err != nil {
			t.Fatalf("bad test IP %q: %v", tc.ip, err)
		}
		if got := IsBlockedIP(ip); got != tc.blocked {
			t.Errorf("IsBlockedIP(%s) = %v, want %v", tc.ip, got, tc.blocked)
		}
	}
}

func TestAssertPublicHost_Literals(t *testing.T) {
	ctx := context.Background()
	blocked := []string{"localhost", "127.0.0.1", "192.168.0.5", "10.0.0.1", "::1", "169.254.0.1"}
	for _, h := range blocked {
		if err := AssertPublicHost(ctx, h); err == nil {
			t.Errorf("AssertPublicHost(%q) = nil, want blocked", h)
		}
	}
	// Public literal IPs must pass without DNS.
	allowed := []string{"8.8.8.8", "1.1.1.1"}
	for _, h := range allowed {
		if err := AssertPublicHost(ctx, h); err != nil {
			t.Errorf("AssertPublicHost(%q) = %v, want allowed", h, err)
		}
	}
}
