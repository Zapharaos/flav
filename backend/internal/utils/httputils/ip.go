package httputils

import (
	"net"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
)

// ResolveClientIP stores the client IP in the request context for ClientIP. It only
// believes X-Forwarded-For hops added by proxies on private or loopback networks (the
// Docker network, the LAN, a VPN tunnel), so a client cannot forge its address.
var ResolveClientIP = middleware.ClientIPFromXFF(
	"127.0.0.0/8", "::1/128",
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7",
	"100.64.0.0/10", // carrier-grade NAT range, used by WireGuard overlays
)

// ClientIP returns the IP resolved by ResolveClientIP, or the peer address (port
// stripped) when every hop is private, e.g. a client on the LAN.
func ClientIP(r *http.Request) string {
	if ip := middleware.GetClientIP(r.Context()); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// RateLimitKey is an httprate key function that buckets requests by client IP.
func RateLimitKey(r *http.Request) (string, error) {
	return httprate.CanonicalizeIP(ClientIP(r)), nil
}
