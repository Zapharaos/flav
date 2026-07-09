// Package wishlist holds a single user-owned, family-shared entity: the wish list —
// a lightweight, unplanned collection of meal wishes. Each item is either a recipe
// accessible to the owner (owned or shared) or free text. Unlike the planning domain
// (meal plans / shopping lists), wish lists are NOT shared with individuals: sharing
// is family-only via the implicit family scope (a family_private opt-out flag),
// mirroring recipes. There is therefore no per-list share table and no explicit share
// action. The package depends read-only on the recipes package to validate recipe
// references (never touching the recipe/share schema directly) and reuses its Source
// vocabulary; it is independent of the planning package.
package wishlist

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// permOwner is the effective permission returned for the owner of a wish list. It is
// stronger than a family member's implicit edit access and is never persisted.
const permOwner = "owner"

// permFamily is the effective permission granted to a co-member of the owner's family
// group (edit-strength): a family member can add/remove wishes.
const permFamily = "edit"

var (
	// ErrWishListNameRequired is returned when a payload has no name.
	ErrWishListNameRequired = errors.New("wish-list-name-required")
	// ErrWishListNameConflict is returned when a user already has an active list with
	// the same (case-insensitive) name.
	ErrWishListNameConflict = errors.New("wish-list-name-conflict")
	// ErrWishListNotFound is returned when a list does not exist or is not accessible
	// to the acting user.
	ErrWishListNotFound = errors.New("wish-list-not-found")
	// ErrWishItemInvalid is returned when an item payload carries neither a recipe nor
	// a label, or references a recipe the owner cannot access.
	ErrWishItemInvalid = errors.New("wish-list-item-invalid")
	// ErrWishItemNotFound is returned when an item does not exist in the list.
	ErrWishItemNotFound = errors.New("wish-list-item-not-found")
	// ErrForbidden is returned when a family member holding only read-equivalent access
	// attempts a mutation (currently unreachable — family access is edit — but kept for
	// symmetry with the planning domain and future read-only grants).
	ErrForbidden = errors.New("wish-list-forbidden")
)

// canEdit reports whether an effective permission allows mutations (owner or family).
func canEdit(permission string) bool {
	return permission == permOwner || permission == permFamily
}

// WishList is a user-owned, named collection of meal wishes. ItemCount is derived at
// read time and never persisted. ArchivedAt is nil for an active list.
// OwnerEmail/OwnerName/Permission are populated by list and detail queries.
// PrivateRecipeCount is the number of distinct wished recipes marked family_private by
// someone other than the current viewer.
type WishList struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	UserID      uuid.UUID  `json:"userId" db:"user_id"`
	Name        string     `json:"name" db:"name"`
	Description string     `json:"description" db:"description"`
	ArchivedAt  *time.Time `json:"archivedAt,omitempty" db:"archived_at"`
	// FamilyPrivate, when true, hides this list from the owner's family group.
	FamilyPrivate bool `json:"familyPrivate" db:"family_private"`
	// Source indicates the origin in a unified listing: "mine" or "family".
	Source string `json:"source" db:"-"`
	dbutils.ModelTimes

	// ItemCount is the number of ACTIVE (not yet fulfilled) wishes — the outstanding
	// count. FulfilledCount is the number of wishes marked done.
	ItemCount          int    `json:"itemCount" db:"item_count"`
	FulfilledCount     int    `json:"fulfilledCount" db:"fulfilled_count"`
	OwnerEmail         string `json:"ownerEmail" db:"owner_email"`
	OwnerName          string `json:"ownerName" db:"owner_name"`
	Permission         string `json:"permission" db:"permission"`
	PrivateRecipeCount int    `json:"privateRecipeCount" db:"private_recipe_count"`
	// SharedWithFamily is true when the owner is in a family group and familyPrivate is false.
	SharedWithFamily bool `json:"sharedWithFamily" db:"shared_with_family"`
}

// WishListListFilter holds the filters for the unified ListWishLists query.
type WishListListFilter struct {
	// Archived selects between active (false) and archived (true) lists.
	Archived bool
	// Sources filters by origin; nil/empty returns all (mine + family).
	Sources []string
}

// WishListItem is one wish: either a reference to a recipe accessible to the list owner
// (RecipeID set, owned or shared) or free text (Label). RecipeTitle is denormalized from
// the linked recipe at read time; when RecipeAccessible is false the viewer cannot see
// the recipe (it is family_private to another member) and RecipeTitle is blank. Note is
// an optional free-text annotation.
type WishListItem struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	WishListID uuid.UUID  `json:"wishListId" db:"wish_list_id"`
	RecipeID   *uuid.UUID `json:"recipeId,omitempty" db:"recipe_id"`
	Label      string     `json:"label" db:"label"`
	Note       string     `json:"note" db:"note"`
	// FulfilledAt is nil for an active wish and carries the completion time once a family
	// member ticks it off (made / no longer wanted).
	FulfilledAt *time.Time `json:"fulfilledAt,omitempty" db:"fulfilled_at"`
	dbutils.ModelTimes

	RecipeTitle string `json:"recipeTitle,omitempty" db:"recipe_title"`
	// RecipeAccessible is true when the item has no recipe (free-text label) or when the
	// linked recipe is visible to the current viewer. False means the recipe is
	// family_private to another member — the UI should show a placeholder.
	RecipeAccessible bool `json:"recipeAccessible" db:"recipe_accessible"`
}

// WishListInput is the create/update payload for a wish list.
type WishListInput struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	FamilyPrivate bool   `json:"familyPrivate"`
}

// Normalize trims surrounding whitespace before validation/persistence.
func (in *WishListInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
}

// IsValid checks the wish-list payload.
func (in WishListInput) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrWishListNameRequired
	}
	return true, nil
}

// WishListItemInput is the create/update payload for a single wish. RecipeID, when set,
// must reference a recipe accessible to the list owner (owned or shared); otherwise Label
// carries the free text. Note is an optional annotation.
type WishListItemInput struct {
	RecipeID *uuid.UUID `json:"recipeId"`
	Label    string     `json:"label"`
	Note     string     `json:"note"`
}

// Normalize trims the label and note.
func (in *WishListItemInput) Normalize() {
	in.Label = strings.TrimSpace(in.Label)
	in.Note = strings.TrimSpace(in.Note)
}

// IsValid requires a wish to carry either a recipe or a non-empty label.
func (in WishListItemInput) IsValid() (bool, error) {
	if in.RecipeID == nil && in.Label == "" {
		return false, ErrWishItemInvalid
	}
	return true, nil
}

// WishListDetail is a wish list with its items. OwnerEmail, OwnerName, Permission and
// PrivateRecipeCount are inherited from the embedded WishList.
type WishListDetail struct {
	WishList
	Items []WishListItem `json:"items"`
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
