package router

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/Zapharaos/flav/backend/internal/auth"
	"github.com/Zapharaos/flav/backend/internal/handlers"
	mcpapi "github.com/Zapharaos/flav/backend/internal/mcp"
	"github.com/Zapharaos/flav/backend/internal/utils/httputils"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

type Router struct {
	Router  *chi.Mux
	handler *handlers.Handler
	auth    *auth.Auth
}

func New(auth *auth.Auth) *Router {
	r := chi.NewRouter()

	// A good base middleware stack
	r.Use(middleware.RequestID)
	r.Use(httputils.ResolveClientIP(viper.GetStringSlice("server.trusted_proxies")))
	r.Use(middleware.Recoverer)

	r.Use(zapChiLogger(zap.L(), "router"))
	r.Use(securityHeaders)
	r.Use(middleware.Compress(5, "text/html", "text/css", "text/javascript", "application/json", "image/svg+xml"))

	// Set a timeout value on the request context (ctx), that will signal
	// through ctx.Done() that the request has timed out and further
	// processing should be stopped.
	r.Use(middleware.Timeout(60 * time.Second))

	// Apply CORS middleware only if enabled in config
	if viper.GetBool("cors.enabled") {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   viper.GetStringSlice("cors.allowed_origins"),
			AllowedMethods:   viper.GetStringSlice("cors.allowed_methods"),
			AllowedHeaders:   viper.GetStringSlice("cors.allowed_headers"),
			ExposedHeaders:   []string{"Link"},
			AllowCredentials: viper.GetBool("cors.allow_credentials"),
			MaxAge:           viper.GetInt("cors.max_age"),
		}))
		zap.L().Info("CORS enabled with origins", zap.Strings("allowed_origins", viper.GetStringSlice("cors.allowed_origins")))
	} else {
		zap.L().Info("CORS disabled")
	}

	router := &Router{
		Router:  r,
		handler: handlers.NewHandler(),
		auth:    auth,
	}

	r.Route("/api/v1", func(r chi.Router) {
		// Upper bound for every body, uploads included; the upload handlers set lower ones
		r.Use(mcpapi.LimitBody)

		// Public routes
		r.Group(router.buildPublic(auth))

		// MCP endpoint — authenticated via MCP tokens (not the JWT middleware).
		// RateLimiter throttles per token (protecting the token lookup too).
		mcpHandler := mcpapi.NewHandler()
		r.With(mcpapi.RateLimiter(), mcpapi.Middleware).Handle("/mcp", mcpHandler)

		// Media download routes: JWT accepted via Authorization header OR ?token=
		// query param so that <video src="...?token=..."> works in browsers
		// (which cannot inject headers on media element requests).
		// Registered before the standard auth group so chi routes them independently.
		r.Group(func(r chi.Router) {
			r.Use(auth.MediaMiddleware)
			r.Get("/user/recipes/{id}/images/{imageId}", handlers.DownloadRecipeImage)
		})

		// All other authenticated routes: header-only JWT.
		r.Group(func(r chi.Router) {
			r.Use(auth.Middleware)

			r.Route("/admin", func(r chi.Router) {
				r.Group(router.buildAdmin())
			})

			r.Route("/user", func(r chi.Router) {
				r.Group(router.buildUser())
			})
		})

	})

	if _, err := os.Stat(webDir); err == nil {
		r.Get("/*", serveWebApp(webDir))
		r.Head("/*", serveWebApp(webDir))
	} else {
		zap.L().Info("Web app not found, serving the API only", zap.String("dir", webDir))
	}

	return router
}

// PrintAllRoutes prints all routes to the console
func (router *Router) PrintAllRoutes() {
	walkFunc := func(method string, route string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		fmt.Printf("%s %s\n", method, route)
		return nil
	}

	if err := chi.Walk(router.Router, walkFunc); err != nil {
		fmt.Printf("Logging err: %s\n", err.Error())
	}
}
