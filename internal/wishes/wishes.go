// Package wishes holds a single flat, family-shared entity: the wish — one meal wish
// owned by its author, either a recipe accessible to them or free text. There is no list
// container: every user contributes to one implicit family pool, and reads mix the
// viewer's own wishes with their family's (non-private ones). A wish can be marked
// private (author-only). Anyone who can see a wish can mutate it (mark fulfilled /
// delete), so an idea does not linger when the person who cooks it is not the one who
// added it. The package depends read-only on the recipes package to validate recipe
// references and reuse its Source vocabulary; it is independent of the planning package.
package wishes

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	// ErrWishNotFound is returned when a wish does not exist or is not accessible to the
	// acting user.
	ErrWishNotFound = errors.New("wish-not-found")
	// ErrWishInvalid is returned when a wish payload carries neither a recipe nor a
	// label, or references a recipe the author cannot access.
	ErrWishInvalid = errors.New("wish-invalid")
	// ErrForbidden is reserved for future read-only cases; currently unused because
	// visibility already implies mutability.
	ErrForbidden = errors.New("wish-forbidden")
)

// Wish is one meal wish: either a reference to a recipe accessible to its author
// (RecipeID set) or free text (Label), with an optional Note. It is family-visible unless
// Private. FulfilledAt is nil while active; FulfilledByID records who ticked it off.
// RecipeTitle is denormalized at read time and blanked (with RecipeAccessible=false) when
// the linked recipe is family_private to another member. Source is "mine" or "family".
type Wish struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	UserID        uuid.UUID  `json:"userId" db:"user_id"`
	RecipeID      *uuid.UUID `json:"recipeId,omitempty" db:"recipe_id"`
	Label         string     `json:"label" db:"label"`
	Note          string     `json:"note" db:"note"`
	Private       bool       `json:"private" db:"private"`
	FulfilledAt   *time.Time `json:"fulfilledAt,omitempty" db:"fulfilled_at"`
	FulfilledByID *uuid.UUID `json:"fulfilledById,omitempty" db:"fulfilled_by_id"`
	dbutils.ModelTimes

	// Source indicates the origin in the unified pool: "mine" or "family".
	Source string `json:"source" db:"-"`
	// OwnerEmail/OwnerName identify the wish's author (resolved by JOIN).
	OwnerEmail string `json:"ownerEmail" db:"owner_email"`
	OwnerName  string `json:"ownerName" db:"owner_name"`
	// FulfilledByName is the display name of whoever ticked the wish off (empty if none).
	FulfilledByName string `json:"fulfilledByName,omitempty" db:"fulfilled_by_name"`
	// RecipeTitle is the linked recipe's title, blank when the wish is free-text or the
	// recipe is family_private to another member.
	RecipeTitle string `json:"recipeTitle,omitempty" db:"recipe_title"`
	// RecipeAccessible is true when the wish has no recipe or the linked recipe is visible
	// to the viewer. False means the recipe is family_private to another member.
	RecipeAccessible bool `json:"recipeAccessible" db:"recipe_accessible"`
}

// WishFilter holds the filters for the unified ListWishes query.
type WishFilter struct {
	// Sources filters by origin; nil/empty returns all (mine + family).
	Sources []string
	// FamilyID narrows the "family" source to a single group the viewer belongs to.
	// Nil = every group. Only meaningful together with the "family" source.
	FamilyID *uuid.UUID
	// Fulfilled selects active (false) or done (true) wishes; nil returns both
	// (no completion filter).
	Fulfilled *bool
	// Limit/Offset paginate; Limit 0 means the repository default.
	Limit  uint64
	Offset uint64
}

// WishInput is the create/update payload for a wish. RecipeID, when set, must reference a
// recipe accessible to the author; otherwise Label carries the free text. Private, when
// true, hides the wish from the author's family.
type WishInput struct {
	RecipeID *uuid.UUID `json:"recipeId"`
	Label    string     `json:"label"`
	Note     string     `json:"note"`
	Private  bool       `json:"private"`
}

// Normalize trims the label and note.
func (in *WishInput) Normalize() {
	in.Label = strings.TrimSpace(in.Label)
	in.Note = strings.TrimSpace(in.Note)
}

// IsValid requires a wish to carry either a recipe or a non-empty label.
func (in WishInput) IsValid() (bool, error) {
	if in.RecipeID == nil && in.Label == "" {
		return false, ErrWishInvalid
	}
	return true, nil
}

var (
	_globalRepositoryMu sync.RWMutex
	_globalRepository   Repository
)

// R accesses the global repository singleton.
func R() Repository {
	_globalRepositoryMu.RLock()
	defer _globalRepositoryMu.RUnlock()
	return _globalRepository
}

// ReplaceGlobals sets the global repository singleton and returns a restore func.
func ReplaceGlobals(repository Repository) func() {
	_globalRepositoryMu.Lock()
	defer _globalRepositoryMu.Unlock()

	prev := _globalRepository
	_globalRepository = repository
	return func() { ReplaceGlobals(prev) }
}
