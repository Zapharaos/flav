package recipes

import (
	"errors"
	"time"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	ErrIngredientNameRequired = errors.New("ingredient-name-required")
	ErrIngredientNotFound     = errors.New("ingredient-not-found")
	ErrImageNotFound          = errors.New("image-not-found")
)

// Ingredient is an entry in the shared, app-level ingredient library. It is NOT
// user-scoped: every user sees the same catalogue. Any authenticated user may
// create a new ingredient (CreatedBy records who), but only an admin may rename or
// delete one. Names are unique case-insensitively.
type Ingredient struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	Name      string     `json:"name" db:"name"`
	CreatedBy *uuid.UUID `json:"createdBy,omitempty" db:"created_by"`
	// ImageFetchStatus reflects the best-effort Wikimedia image autofetch (see the
	// ImageFetch* constants). Lets clients show a spinner while pending/running and a
	// settled state otherwise. ImageFetchAttemptedAt is the last attempt time (nil if
	// none). Both are read-only; only the autofetch machinery writes them.
	ImageFetchStatus      string     `json:"imageFetchStatus" db:"image_fetch_status" enums:"idle,pending,running,succeeded,no_match,failed,unavailable"`
	ImageFetchAttemptedAt *time.Time `json:"imageFetchAttemptedAt,omitempty" db:"image_fetch_attempted_at"`
	dbutils.ModelTimes
}

// IsValid checks an ingredient before persistence.
func (in Ingredient) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrIngredientNameRequired
	}
	return true, nil
}

// IngredientImage is metadata about a picture attached to a shared ingredient. The
// bytes live in storage under StorageKey, which is never exposed over the API.
type IngredientImage struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	IngredientID uuid.UUID  `json:"ingredientId" db:"ingredient_id"`
	UserID       *uuid.UUID `json:"userId,omitempty" db:"user_id"`
	Position     int        `json:"position" db:"position"`
	FileName     string     `json:"fileName" db:"file_name"`
	StorageKey   string     `json:"-" db:"storage_key"`
	MimeType     string     `json:"mimeType" db:"mime_type"`
	SizeBytes    int64      `json:"sizeBytes" db:"size_bytes"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
}

// Units is the canonical, ordered list of measurement-unit codes suggested for a
// recipe ingredient line. Unlike Courses/Diets this is a SOFT vocabulary: it is the
// single source of truth for the client's unit picker, but it is NOT enforced — the
// recipe_ingredients.unit column stays free-form (varchar) with NO DB CHECK, so an
// unusual or imported unit still round-trips, and the empty unit ("" — e.g. "3 eggs")
// is always valid. Values are locale-independent codes; clients localize them for
// display (e.g. "tsp" → "c. à café"). The MCP recipe_vocabulary tool exposes this
// slice; any client-side list (e.g. flav-ui's unitOptions) mirrors it.
var Units = []string{
	// Mass / weight
	"mg", "g", "kg", "oz", "lb",
	// Volume
	"ml", "cl", "dl", "l", "tsp", "tbsp", "cup", "fl_oz", "pint", "quart", "gallon",
	// Count
	"piece", "dozen",
	// Small cooking amounts
	"pinch", "dash", "drop", "splash", "drizzle", "handful", "knob", "to_taste",
	// Natural portions / shapes
	"slice", "clove", "sprig", "bunch", "stalk", "stick", "leaf", "head", "fillet",
	"cube", "wedge", "zest", "ball", "scoop", "roll", "sheet", "strip",
	// Packaging
	"can", "jar", "bottle", "glass", "packet", "sachet", "bag", "box", "carton",
}

// RecipeIngredient is one line of a recipe's ingredient list: a reference to a
// shared Ingredient together with the quantity/unit specific to this recipe.
// Name is denormalized from the linked ingredient at read time for convenience.
type RecipeIngredient struct {
	ID           uuid.UUID `json:"id" db:"id"`
	RecipeID     uuid.UUID `json:"recipeId" db:"recipe_id"`
	IngredientID uuid.UUID `json:"ingredientId" db:"ingredient_id"`
	Name         string    `json:"name" db:"name"`
	Position     int       `json:"position" db:"position"`
	Quantity     *float64  `json:"quantity,omitempty" db:"quantity"`
	// Unit is a free-form measurement unit; see Units for the suggested code list.
	Unit string `json:"unit" db:"unit"`
	Note string `json:"note" db:"note"`
}

// IngredientInput is one line of the recipe create/update payload. The ingredient
// is addressed by name (resolved to a shared library entry, created if new).
type IngredientInput struct {
	Name     string   `json:"name"`
	Quantity *float64 `json:"quantity"`
	Unit     string   `json:"unit"`
	Note     string   `json:"note"`
}
