package router

import (
	"net/http"
	"time"

	"github.com/Zapharaos/flav/backend/internal/auth"
	"github.com/Zapharaos/flav/backend/internal/auth/sso"
	"github.com/Zapharaos/flav/backend/internal/handlers"
	"github.com/Zapharaos/flav/backend/internal/utils/httputils"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

func (router *Router) buildPublic(auth *auth.Auth) func(r chi.Router) {
	return func(r chi.Router) {
		// Health
		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		// Upload limits — public so that clients can show constraints before login.
		r.Get("/limits", handlers.GetLimits)

		// Auth (token, registration)
		r.Route("/auth", func(r chi.Router) {
			r.Group(router.buildPublicAuth(auth))
		})
	}
}

func (router *Router) buildPublicAuth(auth *auth.Auth) func(r chi.Router) {
	return func(r chi.Router) {
		// Authenticate with email + password → JWT.
		// Rate-limited per IP to blunt credential-stuffing and brute-force
		// attempts (the per-account soft-lock is a second, complementary layer).
		r.With(loginRateLimit()).Post("/token", auth.GetToken)
		r.With(loginRateLimit()).Post("/token/2fa", auth.GetTokenTwoFactor)

		// User registration (can be disabled via auth.registration.enabled).
		// Rate-limited per IP to prevent mass account creation.
		if viper.GetBool("auth.registration.enabled") {
			r.With(limitByIP(5, time.Hour)).Post("/register", handlers.RegisterUser)
			zap.L().Info("User registration enabled")
		} else {
			zap.L().Warn("User registration is disabled (auth.registration.enabled=false).")
		}

		// SSO (OIDC) — backend-driven Authorization Code + PKCE.
		if sso.Enabled() {
			r.Route("/sso", func(r chi.Router) {
				r.With(limitByIP(20, time.Minute)).Get("/{provider}/login", auth.SSOLogin)
				r.With(limitByIP(20, time.Minute)).Get("/{provider}/callback", auth.SSOCallback)
				r.With(limitByIP(20, time.Minute)).Post("/exchange", auth.SSOExchange)
			})
			zap.L().Info("SSO login enabled")
		}
	}
}

// loginRateLimit is the per-IP login limit set by rate_limit.auth in the config.
func loginRateLimit() func(http.Handler) http.Handler {
	requests := viper.GetInt("rate_limit.auth.max_requests")
	if requests <= 0 {
		requests = 10
	}
	window := viper.GetDuration("rate_limit.auth.window")
	if window <= 0 {
		window = time.Minute
	}
	return limitByIP(requests, window)
}

// limitByIP limits requests per client IP, unless rate_limit.enabled is false.
func limitByIP(requests int, window time.Duration) func(http.Handler) http.Handler {
	if viper.IsSet("rate_limit.enabled") && !viper.GetBool("rate_limit.enabled") {
		return func(next http.Handler) http.Handler { return next }
	}
	return httprate.LimitBy(requests, window, httputils.RateLimitKey)
}
