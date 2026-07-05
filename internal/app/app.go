package app

import (
	"os"
	"time"

	"github.com/Zapharaos/flav-backend/internal/auth/sso"
	"github.com/Zapharaos/flav-backend/internal/database"
	"github.com/Zapharaos/flav-backend/internal/imagesearch"
	"github.com/Zapharaos/flav-backend/internal/imagesvc"
	"github.com/Zapharaos/flav-backend/internal/kvstore"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/storage"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// RecoverPanic is a function that recovers from a panic and logs the error.
func RecoverPanic() {
	if r := recover(); r != nil {
		zap.L().Error("Unhandled panic occurred", zap.Any("panic", r))
		panic(r)
	}
}

// CleanResources is a function that closes all app resources including databases.
func CleanResources() {
	database.DB().CloseAll()
}

// Init initializes the application.
func Init(version, buildDate string) {
	initBootstrapLogger()
	initializeConfig()
	initLogger(viper.GetBool("logger.production"))

	// Route go-spit (file export) logs through the global zap logger.
	initSpitLogger()

	zap.L().Info("Starting Flav API", zap.String("version", version), zap.String("build_date", buildDate))

	// Initialize utilities
	utils.RunInitWithTime(utils.InitDate, "Initializing Date")
	utils.RunInitWithTime(database.DB().GeoIP().Init, "Initializing GeoIP")
	utils.RunInitWithTime(sso.Init, "Initializing SSO")
	utils.RunInitWithTime(initStorage, "Initializing Storage")

	// Initialize Postgres and repositories
	utils.RunInitWithTime(func() {
		_ = InitPostgres()
	}, "Initializing Postgres")

	// Start Postgres health monitoring
	database.StartHealthMonitoring("Postgres", 30*time.Second, database.DB().Postgres(), func() {
		if InitPostgres() {
			utils.RunInitWithTime(initPostgresRepositories, "Initializing Postgres Repositories")
		}
	})

	if database.DB().Postgres().IsHealthy() {
		utils.RunInitWithTime(initPostgresRepositories, "Initializing Postgres Repositories")
		utils.RunInitWithTime(createSuperUser, "Create Postgres superuser")
		startSessionJanitor()
	}

	// Initialize the ephemeral key-value store (JWT revocation, SSO flow state,
	// login throttle). In-memory by default; Redis when redis.enabled is true.
	utils.RunInitWithTime(initKVStore, "Initializing key-value store")

	// Wire the web image-lookup provider and (optionally) the autofetch workers.
	utils.RunInitWithTime(initImages, "Initializing image lookup")
}

// initImages configures the web image-lookup provider used to illustrate shared
// ingredients/utensils and, when images.autofetch_on_create is enabled, starts the
// background worker pool and registers the library-creation hook. When no provider
// is configured the feature (including the manual admin refetch) stays disabled.
func initImages() {
	provider := viper.GetString("images.provider")
	if provider == "" {
		zap.L().Info("Image lookup disabled (images.provider is empty)")
		return
	}

	timeout := time.Duration(viper.GetInt("images.timeout_seconds")) * time.Second
	switch provider {
	case "wikimedia":
		imagesearch.ReplaceGlobals(imagesearch.NewWikimedia(
			viper.GetString("images.wikimedia_lang"), timeout, viper.GetFloat64("images.min_match")))
	default:
		zap.L().Warn("Unknown images.provider, image lookup disabled", zap.String("provider", provider))
		return
	}
	zap.L().Info("Image lookup provider ready", zap.String("provider", provider))

	if !viper.GetBool("images.autofetch_on_create") {
		zap.L().Info("Image autofetch-on-create disabled (manual refetch still available)")
		return
	}
	imagesvc.StartAutofetch(viper.GetInt("images.autofetch_workers"), viper.GetInt("images.autofetch_queue_size"))
	recipes.SetLibraryEntryCreatedHook(imagesvc.EnqueueAutofetch)
}

// initKVStore selects the key-value backend. When redis.enabled is false (the
// lightweight default) an in-process store is used — no external dependency, but
// state is lost on restart and not shared across replicas. When true, Redis is
// used (required for multi-instance deployments) with health-monitored reconnects.
func initKVStore() {
	if !viper.GetBool("redis.enabled") {
		kvstore.ReplaceGlobals(kvstore.NewMemoryStore())
		zap.L().Info("Key-value store: in-memory (redis.enabled=false)")
		return
	}

	if InitRedis() {
		zap.L().Info("Key-value store: Redis")
	} else {
		zap.L().Warn("redis.enabled=true but Redis is unreachable — retrying in the background; reads fail open until it connects")
	}

	// The Redis-backed store resolves the current client lazily, so it transparently
	// picks up reconnections performed by the health monitor.
	kvstore.ReplaceGlobals(kvstore.NewRedisStore(func() *redis.Client {
		return database.DB().Redis().Client
	}))

	database.StartHealthMonitoring("Redis", 30*time.Second, database.DB().Redis(), func() {
		InitRedis()
	})
}

// startSessionJanitor launches a background goroutine that periodically removes
// expired rows from user_sessions. Sessions are retained for 30 days after their
// expiry to preserve a short audit trail; anything older is purged. The first
// pass runs immediately so the table is cleaned on every restart.
func startSessionJanitor() {
	run := func() {
		db := database.DB().Postgres()
		if db.DB == nil {
			return
		}
		result, err := db.DB.Exec(
			`DELETE FROM user_sessions WHERE expires_at < NOW() - INTERVAL '30 days'`,
		)
		if err != nil {
			zap.L().Warn("session janitor: cleanup failed", zap.Error(err))
			return
		}
		if n, _ := result.RowsAffected(); n > 0 {
			zap.L().Info("session janitor: purged expired sessions", zap.Int64("count", n))
		}
	}

	go func() {
		run()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()
}

// initStorage wires the global file storage backend. Only a local disk backend
// is available today; the base directory is created if missing.
func initStorage() {
	basePath := viper.GetString("storage.attachments_path")
	if basePath == "" {
		basePath = "data/attachments"
	}
	if err := os.MkdirAll(basePath, 0o750); err != nil {
		zap.L().Error("Failed to create attachments storage directory", zap.String("path", basePath), zap.Error(err))
	}
	storage.ReplaceGlobals(storage.NewLocalStorage(basePath))
	zap.L().Info("Storage initialized (local disk)", zap.String("path", basePath))
}
