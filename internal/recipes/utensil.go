package recipes

import (
	"errors"
	"time"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	ErrUtensilNameRequired  = errors.New("utensil-name-required")
	ErrUtensilNotFound      = errors.New("utensil-not-found")
	ErrUtensilImageNotFound = errors.New("utensil-image-not-found")
)

// Utensil is an entry in the shared, app-level utensil library. Same rules as
// Ingredient: shared by all users, created by anyone, edited/deleted by admins
// only, names unique case-insensitively.
type Utensil struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	Name      string     `json:"name" db:"name"`
	CreatedBy *uuid.UUID `json:"createdBy,omitempty" db:"created_by"`
	// ImageFetchStatus / ImageFetchAttemptedAt mirror Ingredient: the outcome of the
	// best-effort image autofetch (see the ImageFetch* constants). Read-only.
	ImageFetchStatus      string     `json:"imageFetchStatus" db:"image_fetch_status" enums:"idle,pending,running,succeeded,no_match,failed,unavailable"`
	ImageFetchAttemptedAt *time.Time `json:"imageFetchAttemptedAt,omitempty" db:"image_fetch_attempted_at"`
	dbutils.ModelTimes
}

// IsValid checks a utensil before persistence.
func (u Utensil) IsValid() (bool, error) {
	if u.Name == "" {
		return false, ErrUtensilNameRequired
	}
	return true, nil
}

// UtensilImage is metadata about a picture attached to a shared utensil (mirror of
// IngredientImage). The bytes live in storage under StorageKey, never exposed over
// the API. A nil UserID marks a server-fetched image.
type UtensilImage struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	UtensilID  uuid.UUID  `json:"utensilId" db:"utensil_id"`
	UserID     *uuid.UUID `json:"userId,omitempty" db:"user_id"`
	Position   int        `json:"position" db:"position"`
	FileName   string     `json:"fileName" db:"file_name"`
	StorageKey string     `json:"-" db:"storage_key"`
	MimeType   string     `json:"mimeType" db:"mime_type"`
	SizeBytes  int64      `json:"sizeBytes" db:"size_bytes"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
}
