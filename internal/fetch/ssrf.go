package fetch

import (
	"context"
	"fmt"
	"net"
	"net/netip"
)

// cgnat is the RFC 6598 carrier-grade NAT range, which netip's IsPrivate does
// not cover.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// IsBlockedIP reports whether ip is in a private, loopback, link-local,
// multicast, unspecified, or CGNAT range and therefore must not be fetched.
func IsBlockedIP(ip netip.Addr) bool {
	ip = ip.Unmap() // collapse IPv4-mapped IPv6 (::ffff:a.b.c.d) to IPv4
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() ||
		cgnat.Contains(ip)
}

// AssertPublicHost rejects a hostname that is a private literal IP, "localhost",
// or that resolves to any blocked address. It is the SSRF gate before every
// outbound fetch (including each redirect hop).
func AssertPublicHost(ctx context.Context, host string) error {
	if host == "localhost" {
		return fmt.Errorf("SSRF blocked: localhost")
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		if IsBlockedIP(ip) {
			return fmt.Errorf("SSRF blocked: %s is a private/loopback/link-local address", host)
		}
		return nil
	}

	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return fmt.Errorf("DNS resolution failed for %s: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("DNS resolution failed for %s", host)
	}
	for _, ip := range addrs {
		if IsBlockedIP(ip) {
			return fmt.Errorf("SSRF blocked: %s resolves to private IP %s", host, ip)
		}
	}
	return nil
}
