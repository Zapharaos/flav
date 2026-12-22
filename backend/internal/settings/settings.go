// Package settings stores the application settings the administrators change at runtime
// (key / JSON value).
package settings

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sync"

	"github.com/jmoiron/sqlx"
	"github.com/spf13/viper"
)

// Repository is a storage interface for the application settings.
type Repository interface {
	// Get unmarshals the value of key into out and reports whether it exists.
	Get(key string, out any) (bool, error)
	Set(key string, value any) error
}

var (
	_mu   sync.RWMutex
	_repo Repository
)

// R is used to access the global repository singleton.
func R() Repository {
	_mu.RLock()
	defer _mu.RUnlock()
	return _repo
}

// ReplaceGlobals affects a new repository to the global repository singleton.
func ReplaceGlobals(r Repository) func() {
	_mu.Lock()
	defer _mu.Unlock()
	prev := _repo
	_repo = r
	return func() { ReplaceGlobals(prev) }
}

// PostgresRepository implements Repository on Postgres.
type PostgresRepository struct {
	conn *sqlx.DB
}

func NewPostgresRepository(conn *sqlx.DB) *PostgresRepository {
	return &PostgresRepository{conn: conn}
}

func (r *PostgresRepository) Get(key string, out any) (bool, error) {
	var raw []byte
	err := r.conn.Get(&raw, `SELECT value FROM app_settings WHERE key = $1`, key)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(raw, out)
}

func (r *PostgresRepository) Set(key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = r.conn.Exec(`INSERT INTO app_settings (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, key, string(raw))
	return err
}

const signupKey = "signup_enabled"

var (
	// ErrSignupDisabled is returned when a new account is refused.
	ErrSignupDisabled = errors.New("signup-disabled")
	// ErrSignupLocked is returned when the server configuration closes the signups.
	ErrSignupLocked = errors.New("signup-locked-by-config")
)

// Signup tells whether anyone may create an account.
type Signup struct {
	Enabled bool `json:"signupEnabled"`
	// Locked is set when auth.registration.enabled = false closes the registration by
	// email, whatever the administrators chose.
	Locked bool `json:"signupLocked"`
}

// GetSignup returns the effective setting: the configuration when it closes the signups,
// then the administrators' choice, then open.
func GetSignup() (Signup, error) {
	if !viper.GetBool("auth.registration.enabled") {
		return Signup{Locked: true}, nil
	}
	enabled := true
	_, err := R().Get(signupKey, &enabled)
	return Signup{Enabled: enabled && err == nil}, err
}

// SetSignup stores the administrators' choice.
func SetSignup(enabled bool) error {
	if !viper.GetBool("auth.registration.enabled") {
		return ErrSignupLocked
	}
	return R().Set(signupKey, enabled)
}

// CheckSSOSignup returns ErrSignupDisabled when a first SSO login may not create an account.
// The configuration only ever closed the registration by email, so it does not count here:
// deployments with auth.registration.enabled = false keep creating accounts through SSO.
func CheckSSOSignup() error {
	signup, err := GetSignup()
	if err == nil && !signup.Enabled && !signup.Locked {
		return ErrSignupDisabled
	}
	return err
}
