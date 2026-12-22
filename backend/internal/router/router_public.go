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
		r.With(httprate.LimitBy(10, time.Minute, httputils.RateLimitKey)).Post("/token", auth.GetToken)

		// User registration (can be disabled via auth.registration.enabled).
		// Rate-limited per IP to prevent mass account creation.
		if viper.GetBool("auth.registration.enabled") {
			r.With(httprate.LimitBy(5, time.Hour, httputils.RateLimitKey)).Post("/register", handlers.RegisterUser)
			zap.L().Info("User registration enabled")
		} else {
			zap.L().Warn("User registration is disabled (auth.registration.enabled=false).")
		}

		// SSO (OIDC) — backend-driven Authorization Code + PKCE.
		if sso.Enabled() {
			r.Route("/sso", func(r chi.Router) {
				r.With(httprate.LimitBy(20, time.Minute, httputils.RateLimitKey)).Get("/{provider}/login", auth.SSOLogin)
				r.With(httprate.LimitBy(20, time.Minute, httputils.RateLimitKey)).Get("/{provider}/callback", auth.SSOCallback)
				r.With(httprate.LimitBy(20, time.Minute, httputils.RateLimitKey)).Post("/exchange", auth.SSOExchange)
			})
			zap.L().Info("SSO login enabled")
		}
	}
}
