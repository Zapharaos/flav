package planning

import (
	"errors"
	"strings"
	"time"

	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	// ErrShoppingListNameRequired is returned when a payload has no name.
	ErrShoppingListNameRequired = errors.New("shopping-list-name-required")
	// ErrShoppingListNameConflict is returned when a user already has a list with the
	// same (case-insensitive) name.
	ErrShoppingListNameConflict = errors.New("shopping-list-name-conflict")
	// ErrShoppingListNotFound is returned when a list does not exist or is not
	// accessible to the acting user.
	ErrShoppingListNotFound = errors.New("shopping-list-not-found")
	// ErrShoppingItemNameRequired is returned when an item payload has no name.
	ErrShoppingItemNameRequired = errors.New("shopping-list-item-name-required")
	// ErrShoppingItemNotFound is returned when an item does not exist in the list.
	ErrShoppingItemNotFound = errors.New("shopping-list-item-not-found")
)

// ShoppingList is a user-owned, named list of free-form items. ItemCount is derived
// at read time and never persisted. ArchivedAt is nil for an active list.
// OwnerEmail/OwnerName/Permission are populated by list and detail queries.
// PrivateRecipeCount is the number of distinct source recipes that are marked
// family_private by someone other than the current viewer.
type ShoppingList struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	UserID      uuid.UUID  `json:"userId" db:"user_id"`
	Name        string     `json:"name" db:"name"`
	Description string     `json:"description" db:"description"`
	ArchivedAt  *time.Time `json:"archivedAt,omitempty" db:"archived_at"`
	// FamilyIDs are the family groups this list is shared with. Populated on the owner's
	// own reads only (GetShoppingList); empty for other viewers.
	FamilyIDs []uuid.UUID `json:"familyIds" db:"-"`
	// Source indicates the origin in a unified listing: "mine", "family", or "shared".
	Source string `json:"source" db:"-"`
	dbutils.ModelTimes

	ItemCount          int    `json:"itemCount" db:"item_count"`
	OwnerEmail         string `json:"ownerEmail" db:"owner_email"`
	OwnerName          string `json:"ownerName" db:"owner_name"`
	Permission         string `json:"permission" db:"permission"`
	PrivateRecipeCount int    `json:"privateRecipeCount" db:"private_recipe_count"`
	// SharedWithFamily is true when the list is granted to at least one family group the
	// viewer belongs to.
	SharedWithFamily bool `json:"sharedWithFamily" db:"shared_with_family"`
	// ShareCount is the number of explicit (non-family) shares on this list.
	ShareCount int `json:"shareCount" db:"share_count"`
	// FamilyShares / SharedWith mirror the meal-plan fields: the named family groups the
	// viewer shares with this list, and an owner-only capped preview of the explicit
	// recipients. See MealPlan for the full semantics.
	FamilyShares []family.GroupRef        `json:"familyShares" db:"-"`
	SharedWith   []dbutils.ShareRecipient `json:"sharedWith" db:"-"`

	// Raw json_agg columns backing the two fields above; decoded by decodeShareSummary.
	FamilySharesRaw []byte `json:"-" db:"family_shares"`
	SharedWithRaw   []byte `json:"-" db:"shared_with"`
}

// ShoppingListListFilter holds the filters for the unified ListShoppingLists query.
type ShoppingListListFilter struct {
	// Archived selects between active (false) and archived (true) lists.
	Archived bool
	// Sources filters by origin; nil/empty returns all (mine + family + shared).
	Sources []string
	// FamilyIDs narrows the result to lists granted to these family groups (the viewer
	// must belong to each). A non-empty value IMPLIES the family source.
	FamilyIDs []uuid.UUID
	// AuthorIDs narrows the result to lists owned by these users.
	AuthorIDs []uuid.UUID
}

// ShoppingListItem is one line of a shopping list. When the item was generated from a
// recipe (directly or via a meal plan) it carries its source: the global IngredientID
// (aggregation key) and the originating recipe (id + title snapshot). Manually added
// items leave these empty.
// RecipeAccessible is false when source_recipe_id points to a recipe marked
// family_private by someone other than the viewer — the title is blanked in that case.
type ShoppingListItem struct {
	ID                   uuid.UUID  `json:"id" db:"id"`
	ShoppingListID       uuid.UUID  `json:"shoppingListId" db:"shopping_list_id"`
	Position             int        `json:"position" db:"position"`
	Name                 string     `json:"name" db:"name"`
	Quantity             *float64   `json:"quantity,omitempty" db:"quantity"`
	Unit                 string     `json:"unit" db:"unit"`
	Checked              bool       `json:"checked" db:"checked"`
	IngredientID         *uuid.UUID `json:"ingredientId,omitempty" db:"ingredient_id"`
	SourceRecipeID       *uuid.UUID `json:"sourceRecipeId,omitempty" db:"source_recipe_id"`
	SourceRecipeTitle    string     `json:"sourceRecipeTitle,omitempty" db:"source_recipe_title"`
	SourceRecipeImageID  *uuid.UUID `json:"sourceRecipeImageId,omitempty" db:"source_recipe_image_id"`
	SourceRecipeServings *int       `json:"sourceRecipeServings,omitempty" db:"source_recipe_servings"`
	RecipeAccessible     bool       `json:"recipeAccessible" db:"recipe_accessible"`
	dbutils.ModelTimes
}

// ShoppingListInput is the create/update payload for a shopping list.
type ShoppingListInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// FamilyIDs are the family groups this list is shared with. Omit (null) on create to
	// use the families the owner shares with by default; send [] to keep it private. On
	// update, null leaves the current grants untouched.
	FamilyIDs *[]uuid.UUID `json:"familyIds" swaggertype:"array,string"`
}

// Normalize trims surrounding whitespace before validation/persistence.
func (in *ShoppingListInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
}

// IsValid checks the shopping-list payload.
func (in ShoppingListInput) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrShoppingListNameRequired
	}
	return true, nil
}

// ShoppingListItemInput is the create payload for a single item, also used in bulk by
// the recipe/meal-plan generators. The source fields (IngredientID, SourceRecipeID,
// SourceRecipeTitle) are populated by the generators; a manual add leaves them empty.
type ShoppingListItemInput struct {
	Name                 string     `json:"name"`
	Quantity             *float64   `json:"quantity"`
	Unit                 string     `json:"unit"`
	Position             int        `json:"position"`
	IngredientID         *uuid.UUID `json:"ingredientId,omitempty"`
	SourceRecipeID       *uuid.UUID `json:"sourceRecipeId,omitempty"`
	SourceRecipeTitle    string     `json:"sourceRecipeTitle,omitempty"`
	SourceRecipeImageID  *uuid.UUID `json:"sourceRecipeImageId,omitempty"`
	SourceRecipeServings *int       `json:"sourceRecipeServings,omitempty"`
}

// Normalize trims the name and unit.
func (in *ShoppingListItemInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Unit = strings.TrimSpace(in.Unit)
	in.SourceRecipeTitle = strings.TrimSpace(in.SourceRecipeTitle)
}

// IsValid requires a non-empty item name.
func (in ShoppingListItemInput) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrShoppingItemNameRequired
	}
	return true, nil
}

// ShoppingListItemPatch is a partial item update: a nil field is left unchanged. This
// is what powers toggling Checked from a shared recipient. Note: Quantity cannot be
// cleared back to NULL through a patch (nil means "unchanged").
type ShoppingListItemPatch struct {
	Name     *string  `json:"name"`
	Quantity *float64 `json:"quantity"`
	Unit     *string  `json:"unit"`
	Checked  *bool    `json:"checked"`
	Position *int     `json:"position"`
}

// ShoppingListShare grants a user read/edit access to a shopping list. In owner-facing
// listings the SharedWith* fields carry the recipient.
type ShoppingListShare struct {
	ID             uuid.UUID `json:"id" db:"id"`
	ShoppingListID uuid.UUID `json:"shoppingListId" db:"shopping_list_id"`
	OwnerID        uuid.UUID `json:"ownerId" db:"owner_id"`
	SharedWithID   uuid.UUID `json:"sharedWithId" db:"shared_with_id"`
	Permission     string    `json:"permission" db:"permission"`
	dbutils.ModelTimes

	SharedWithEmail string `json:"sharedWithEmail" db:"shared_with_email"`
	SharedWithName  string `json:"sharedWithName" db:"shared_with_name"`
}

// ShoppingListDetail is a list with its ordered items. OwnerEmail, OwnerName, Permission
// and PrivateRecipeCount are inherited from the embedded ShoppingList. Items is the flat
// source of truth; ByRecipe and ByIngredient are two server-computed views over it so
// the frontend can toggle the display without a refetch.
type ShoppingListDetail struct {
	ShoppingList
	Items        []ShoppingListItem     `json:"items"`
	ByRecipe     []RecipeGroup          `json:"byRecipe"`
	ByIngredient []AggregatedIngredient `json:"byIngredient"`
}
