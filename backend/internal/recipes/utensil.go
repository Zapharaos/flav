package recipes

import (
	"errors"
	"time"

	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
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
	dbutils.ModelTimes
}

// IsValid checks a utensil before persistence.
func (u Utensil) IsValid() (bool, error) {
	if u.Name == "" {
		return false, ErrUtensilNameRequired
	}
	return true, nil
}

// RecipeUtensil is one line of a recipe's utensil list: a reference to a shared
// Utensil together with the per-recipe position and note. It mirrors
// RecipeIngredient but carries no quantity/unit (a utensil is either used or not).
// Name is denormalized from the linked utensil at read time for convenience.
type RecipeUtensil struct {
	RecipeID  uuid.UUID `json:"recipeId" db:"recipe_id"`
	UtensilID uuid.UUID `json:"utensilId" db:"utensil_id"`
	Name      string    `json:"name" db:"name"`
	Position  int       `json:"position" db:"position"`
	Note      string    `json:"note" db:"note"`
}

// UtensilInput is one line of the recipe create/update payload. The utensil is
// addressed by name (resolved to a shared library entry, created if new).
type UtensilInput struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

// UtensilImage is metadata about the picture attached to a shared utensil (mirror of
// IngredientImage). A utensil has AT MOST ONE image (UNIQUE on utensil_id); upload or
// refetch replaces it. The bytes live in storage under StorageKey, never exposed over
// the API. A nil UserID marks a server-fetched image.
type UtensilImage struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	UtensilID  uuid.UUID  `json:"utensilId" db:"utensil_id"`
	UserID     *uuid.UUID `json:"userId,omitempty" db:"user_id"`
	FileName   string     `json:"fileName" db:"file_name"`
	StorageKey string     `json:"-" db:"storage_key"`
	MimeType   string     `json:"mimeType" db:"mime_type"`
	SizeBytes  int64      `json:"sizeBytes" db:"size_bytes"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
}
