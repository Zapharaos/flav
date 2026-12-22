package httputils

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	for name, tc := range map[string]struct{ remote, xff, want string }{
		"direct":                      {"203.0.113.7:1234", "", "203.0.113.7"},
		"direct client forging XFF":   {"203.0.113.7:1234", "198.51.100.1", "203.0.113.7"},
		"behind proxies":              {"172.18.0.3:1234", "203.0.113.7, 100.89.137.1", "203.0.113.7"},
		"forged entry before proxies": {"172.18.0.3:1234", "198.51.100.1, 203.0.113.7", "203.0.113.7"},
		"LAN client":                  {"172.18.0.3:1234", "192.168.1.20", "192.168.1.20"},
		"LAN client forging XFF":      {"172.18.0.3:1234", "198.51.100.1, 192.168.1.20", "192.168.1.20"},
		"direct LAN client forging":   {"192.168.1.20:1234", "198.51.100.1", "192.168.1.20"},
		"only trusted hops":           {"172.18.0.3:1234", "172.18.0.1", "172.18.0.3"},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Real-IP", "198.51.100.1")
			r.Header.Set("True-Client-IP", "198.51.100.1")
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			var got string
			ResolveClientIP([]string{"172.16.0.0/12", "100.64.0.0/10"})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = ClientIP(r)
			})).ServeHTTP(httptest.NewRecorder(), r)
			if got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}
