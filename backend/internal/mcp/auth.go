package mcp

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth"
	"github.com/Zapharaos/flav/backend/internal/auth/mcptokens"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/utils/httputils"
	"github.com/go-chi/httprate"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// touchConcurrency caps how many concurrent best-effort "last used" updates may be
// in flight. Beyond this the update is skipped rather than spawning an unbounded
// number of goroutines/DB connections under load.
const touchConcurrency = 32

// mcpRateLimit is the per-token request budget per minute on the MCP endpoint. A
// looping agent or a compromised token cannot exceed it, and because the bucket is
// keyed per token one user's traffic never eats another's budget.
const mcpRateLimit = 120

// mcpIPRateLimit is the request budget per minute of a client IP, all tokens together. The
// tokens are not verified yet at this point: without it, sending a new made-up token each
// time would never be throttled. It leaves room for several users behind one address.
const mcpIPRateLimit = 600

// RateLimiter throttles the MCP endpoint per client IP, then per token, both before the
// token lookup. The bucket key is the token's HMAC hash — never the raw secret.
func RateLimiter() func(http.Handler) http.Handler {
	perIP := httprate.Limit(mcpIPRateLimit, time.Minute, httprate.WithKeyFuncs(httputils.RateLimitKey))
	perToken := httprate.Limit(mcpRateLimit, time.Minute, httprate.WithKeyFuncs(rateLimitKey))
	return func(next http.Handler) http.Handler { return perIP(perToken(next)) }
}

// rateLimitKey buckets by token hash when a bearer is present, else by client IP.
func rateLimitKey(r *http.Request) (string, error) {
	if raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); raw != "" {
		return "tok:" + mcptokens.HashToken(raw), nil
	}
	return httputils.RateLimitKey(r)
}

// touchSem bounds the fire-and-forget TouchLastUsed goroutines.
var touchSem = make(chan struct{}, touchConcurrency)

// LimitBody caps the size of a request body before it is read. It covers the whole API;
// the HTTP upload handlers set their own lower limit. MCP tool payloads can embed
// base64 image bytes, so the cap is derived from the per-file upload limit with room
// for base64 (~33%) inflation and JSON envelope overhead.
func LimitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes())
		next.ServeHTTP(w, r)
	})
}

// maxRequestBytes is the maximum accepted MCP request body. A legitimate file
// (image or video) becomes ~33% larger once base64-encoded and wrapped in JSON,
// so 2× the larger of the two limits leaves comfortable headroom.
func maxRequestBytes() int64 {
	img := imagesvc.MaxImageBytes()
	vid := imagesvc.MaxVideoBytes()
	if vid > img {
		return vid * 2
	}
	return img * 2
}

// Middleware authenticates an MCP request via a bearer MCP token, then injects
// the resolved user into the request context (under app.ContextKeyUser) so tool
// handlers are scoped exactly like the HTTP API. A refused token returns 401, a failed lookup 503:
// a client must not take its token for invalid because the database is down.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if raw == "" {
			unauthorized(w)
			return
		}

		tok, found, err := mcptokens.R().GetByHash(mcptokens.HashToken(raw))
		if err != nil {
			unavailable(w, err)
			return
		}
		if !found || tok.RevokedAt != nil {
			unauthorized(w)
			return
		}
		if tok.ExpiresAt != nil && tok.ExpiresAt.Before(time.Now()) {
			unauthorized(w)
			return
		}

		user, found, err := auth.LoadFullUser(tok.UserID)
		if err != nil {
			unavailable(w, err)
			return
		}
		if !found {
			unauthorized(w)
			return
		}

		touchLastUsed(tok.ID)

		ctx := context.WithValue(r.Context(), app.ContextKeyUser, *user)
		ctx = context.WithValue(ctx, readOnlyKey{}, tok.ReadOnly)
		ctx = context.WithValue(ctx, requestKey{}, r)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// touchLastUsed records a token's last-used time asynchronously and best-effort. It
// is bounded by touchSem: under saturation the update is dropped so a burst of
// requests can never spawn an unbounded number of goroutines. The DB call runs on a
// background context so it is not cancelled by the request's timeout mid-write.
func touchLastUsed(id uuid.UUID) {
	select {
	case touchSem <- struct{}{}:
	default:
		return // saturated: skip this best-effort update
	}
	go func() {
		defer func() { <-touchSem }()
		if err := mcptokens.R().TouchLastUsed(id); err != nil {
			zap.L().Warn("mcp: TouchLastUsed failed", zap.Error(err))
		}
	}()
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.WriteHeader(http.StatusUnauthorized)
}

func unavailable(w http.ResponseWriter, err error) {
	zap.L().Error("mcp: authentication failed", zap.Error(err))
	w.WriteHeader(http.StatusServiceUnavailable)
}
