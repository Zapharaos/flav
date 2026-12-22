package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRateLimiter(t *testing.T) {
	for name, tc := range map[string]struct {
		token func(i int) string
		want  int
	}{
		"one token":      {func(int) string { return "same" }, mcpRateLimit},
		"made-up tokens": {func(i int) string { return fmt.Sprint(i) }, mcpIPRateLimit},
	} {
		t.Run(name, func(t *testing.T) {
			accepted := 0
			h := RateLimiter()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { accepted++ }))
			for i := range mcpIPRateLimit + 50 {
				r := httptest.NewRequest(http.MethodPost, "/", nil)
				r.Header.Set("Authorization", "Bearer "+tc.token(i))
				h.ServeHTTP(httptest.NewRecorder(), r)
			}
			if accepted != tc.want {
				t.Errorf("%d requests accepted, want %d", accepted, tc.want)
			}
		})
	}
}
