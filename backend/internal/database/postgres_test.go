package database

import (
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/spf13/viper"
)

type lazyDatabase struct{}

// Connect opens a handle without reaching a server: the pool settings do not need one.
func (lazyDatabase) Connect() (*sqlx.DB, error) { return sqlx.Open("postgres", "") }

// TestPoolLimitFromConfig reads the shipped config file, so that a key renamed on one side
// only (which means no limit at all) is caught.
func TestPoolLimitFromConfig(t *testing.T) {
	viper.SetConfigFile("../../config/config.yaml")
	t.Cleanup(viper.Reset)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	db := NewPostgresDB(lazyDatabase{})
	defer db.Close()
	if got := db.DB.Stats().MaxOpenConnections; got != 10 {
		t.Fatalf("max open connections = %d, want 10", got)
	}
}
