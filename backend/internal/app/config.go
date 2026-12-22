package app

import (
	"log"
	"os"
	"strings"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// devDefaults maps each sensitive config key to its insecure placeholder value.
var devDefaults = map[string]string{
	"auth.jwt_signing_key": "dev-auth-key-CHANGE-THIS-IN-PRODUCTION",
	"mcp.token_secret":     "dev-mcp-key-CHANGE-THIS-IN-PRODUCTION",
}

// isProductionEnv reports whether the app is running in production. It treats the
// OS APP_ENV=prod signal (which also selects config.prod) as canonical, and also
// honours a config-provided app.env=production. Either source is enough, so
// production hardening still triggers when the app runs purely from FLAV_* env vars
// without a config.prod file present.
func isProductionEnv() bool {
	return os.Getenv("APP_ENV") == "prod" || viper.GetString("app.env") == "production"
}

// validateSecrets checks that sensitive secrets have been replaced with real values.
// In production the app fatals on any weak secret; in development it only warns.
func validateSecrets() {
	isProduction := isProductionEnv()

	for key, placeholder := range devDefaults {
		secret := viper.GetString(key)
		if isProduction {
			if secret == "" || secret == placeholder || len(secret) < 32 {
				zap.L().Fatal("Insecure secret detected in production mode — please set a strong value via the corresponding FLAV_ environment variable",
					zap.String("config_key", key))
			}
		} else {
			if secret == "" || secret == placeholder {
				zap.L().Warn("Using default development secret — INSECURE for production",
					zap.String("config_key", key))
			}
		}
	}
}

const (
	configPath = "config"
	configName = "config"
	envPrefix  = "FLAV"
)

// initializeConfig initialize viper configuration
func initializeConfig() {
	// Load base config (default configuration)
	viper.SetConfigName(configName)
	viper.AddConfigPath(configPath)
	viper.SetConfigType("yaml")

	err := viper.ReadInConfig()
	if err != nil {
		log.Fatalf("Cannot read viper configuration: %s", err)
	}

	// Load production-specific config only if APP_ENV=prod
	env := os.Getenv("APP_ENV")
	if env == "prod" {
		envConfigName := configName + ".prod"
		viper.SetConfigName(envConfigName)
		viper.AddConfigPath(configPath)
		viper.SetConfigType("yaml")

		// Merge production config (non-fatal if not found)
		if err := viper.MergeInConfig(); err != nil {
			if _, ok := err.(viper.ConfigFileNotFoundError); ok {
				log.Printf("Production config file %s.yaml not found, using base config only", envConfigName)
			} else {
				log.Printf("Error reading production config %s.yaml: %s", envConfigName, err)
			}
		} else {
			log.Printf("Loaded production config: %s.yaml", envConfigName)
		}
	} else {
		log.Printf("Using default config.yaml (APP_ENV=%s)", env)
	}

	// Initialize environment variables configuration
	viper.SetEnvPrefix(envPrefix)

	// Replace dots in config keys with underscores for environment variables
	// This allows overriding nested config values with environment variables
	// E.g., logger.production becomes FLAV_LOGGER_PRODUCTION
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Enable automatic environment variable binding
	viper.AutomaticEnv()

	// Bind all keys in config to environment variables
	bindEnvs(viper.AllSettings())

	viperDebugFlag := viper.AllSettings()
	delete(viperDebugFlag, "test") // Remove golang standard test flags for cleaner debug

	validateSecrets()
}

// bindEnvs recursively binds each configuration key to its corresponding environment variable
func bindEnvs(settings map[string]interface{}, parentKey ...string) {
	for key, val := range settings {
		// Create the key path
		combinedKey := key
		if len(parentKey) > 0 {
			combinedKey = strings.Join(append(parentKey, key), ".")
		}

		// Bind the combined key to an environment variable
		if err := viper.BindEnv(combinedKey); err != nil {
			zap.L().Error("Failed to bind env var", zap.String("key", combinedKey), zap.Error(err))
		}

		// If this key contains a nested map, recursively bind its keys too
		if nested, ok := val.(map[string]interface{}); ok {
			bindEnvs(nested, append(parentKey, key)...)
		}
	}
}
