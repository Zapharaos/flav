package httputils

import (
	"net"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
)

// ResolveClientIP stores the client IP in the request context for ClientIP. It only
// believes X-Forwarded-For hops added by the trusted proxies (IPs or CIDR prefixes), so
// a client cannot forge its address. With none, the peer address is used.
func ResolveClientIP(trustedProxies []string) func(http.Handler) http.Handler {
	if len(trustedProxies) == 0 {
		return middleware.ClientIPFromRemoteAddr
	}
	return middleware.ClientIPFromXFF(trustedProxies...)
}

// ClientIP returns the IP resolved by ResolveClientIP, or the peer address (port
// stripped) when every hop is a trusted proxy.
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
