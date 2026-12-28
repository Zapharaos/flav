package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth"
	"github.com/Zapharaos/flav/backend/internal/router"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

var (
	// Version is the binary version + build number
	Version = ""
	// BuildDate is the date of build
	BuildDate = ""
)

//	@version		v1
//	@title			Flav API
//	@description	Backend API for Flav, a personal recipe manager: per-user recipes (ingredients, steps, images, nutrition), shared ingredient & utensil libraries, per-user cuisine/tag references, opt-in sharing (single recipe, whole notebook or named collection), meal plans & shopping lists, in-app notifications, and an MCP server exposing the recipes domain to LLM agents.

//	@contact.name	Zapharaos
//	@contact.url	https://matthieu-freitag.com
//	@contact.email	contact@matthieu-freitag.com

//	@license.name	MIT
//	@license.url	https://github.com/Zapharaos/flav/blob/main/LICENSE

// @securityDefinitions.apikey	Bearer
// @in							header
// @name						Authorization
func main() {
	app.Init(Version, BuildDate)
	defer app.RecoverPanic()   // Catch and log panics
	defer app.CleanResources() // Clean up regardless of shutdown cause

	security := auth.NewAuth(auth.CheckHeader)
	r := router.New(security)

	// Get server configuration from config
	host := viper.GetString("server.host")
	port := viper.GetInt("server.port")
	serverAddr := fmt.Sprintf("%s:%d", host, port)

	srv := &http.Server{
		Addr:    serverAddr,
		Handler: r.Router,
		// No ReadTimeout: it would cut the long uploads.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		var err error
		err = srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Fatal("server listen", zap.Error(err))
		}
	}()
	zap.L().Info("Server started", zap.String("addr", srv.Addr))

	<-done

	zap.L().Info("Gracefully shutting down server")
	zap.L().Info("If you want to force shutdown, press Ctrl+C again (not recommended)")
	go func() {
		<-done
		zap.L().Fatal("User forced shutdown")
	}()

	if err := srv.Shutdown(context.Background()); err != nil {
		zap.L().Fatal("Server shutdown failed", zap.Error(err))
	}

	zap.L().Info("Server shutdown")
}
