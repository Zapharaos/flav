package planning

//go:generate go tool mockgen -source=repository.go -destination=mocks/mock_repository.go -package=mocks

import (
	"sync"
	"time"

	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// Repository is the persistence contract for meal plans and shopping lists. Owner-only
// operations (create/update/delete, sharing) are scoped to the owner. Detail reads and
// entry/item mutations are scoped by effective access (owner or a matching share);
// mutations additionally require an edit-strength permission.
type Repository interface {
	// --- Meal plans ---

	// CreateMealPlan creates a named meal plan for userID. Returns
	// ErrMealPlanNameConflict on a duplicate (case-insensitive) name.
	CreateMealPlan(userID uuid.UUID, input MealPlanInput) (uuid.UUID, error)
	// ListMealPlans returns a unified list of meal plans accessible to viewerID (own,
	// family, and explicitly shared), filtered by filter.Archived and optionally by
	// filter.Sources (nil/empty = all). Each plan carries Source, OwnerEmail, OwnerName,
	// Permission and PrivateRecipeCount.
	ListMealPlans(viewerID uuid.UUID, filter MealPlanListFilter) ([]MealPlan, error)
	// GetMealPlan returns a meal plan accessible to actorID (owner or shared) with its
	// ordered entries, the owner's identity and the actor's effective permission. found
	// is false without access.
	GetMealPlan(actorID, id uuid.UUID) (MealPlanDetail, bool, error)
	// UpdateMealPlan renames / re-describes a meal plan (owner only). Returns
	// ErrMealPlanNotFound when absent/not owned and ErrMealPlanNameConflict on a dup.
	UpdateMealPlan(ownerID, id uuid.UUID, input MealPlanInput) error
	// DeleteMealPlan deletes a meal plan (owner only); entries and shares cascade.
	DeleteMealPlan(ownerID, id uuid.UUID) error
	// SetMealPlanArchived archives (archived=true) or restores (archived=false) a meal
	// plan (owner only). Idempotent. Returns ErrMealPlanNotFound when absent/not owned,
	// and ErrMealPlanNameConflict when restoring collides with an active same-name plan.
	SetMealPlanArchived(ownerID, id uuid.UUID, archived bool) error
	// AddMealPlanEntry appends/creates an entry (edit access required). A non-nil RecipeID
	// must reference a recipe accessible to the plan owner (their own or one shared with
	// them), else ErrMealPlanEntryNotFound.
	AddMealPlanEntry(actorID, mealPlanID uuid.UUID, input MealPlanEntryInput) (uuid.UUID, error)
	// UpdateMealPlanEntry updates an entry's structure and schedule (edit access
	// required); the Cooked status is preserved.
	UpdateMealPlanEntry(actorID, mealPlanID, entryID uuid.UUID, input MealPlanEntryInput) error
	// PatchMealPlanEntry applies a partial status update to an entry (edit access
	// required), e.g. toggling Cooked. A nil patch field is left unchanged.
	PatchMealPlanEntry(actorID, mealPlanID, entryID uuid.UUID, patch MealPlanEntryPatch) error
	// RemoveMealPlanEntry removes an entry (edit access required).
	RemoveMealPlanEntry(actorID, mealPlanID, entryID uuid.UUID) error
	// LastCookedByRecipe returns, for each of the given recipe ids, the most recent time
	// userID cooked it: in one of their own meal plans (an entry with cooked = true, dated
	// by scheduled_at when set else created_at) or outside any plan (MarkRecipeCooked).
	// Recipes never cooked are absent from the map. Feeds the suggestion novelty scoring. An empty ids slice returns an empty map.
	LastCookedByRecipe(userID uuid.UUID, recipeIDs []uuid.UUID) (map[uuid.UUID]time.Time, error)
	// MarkRecipeCooked records that userID cooked an accessible recipe now, outside any
	// meal plan. Returns recipes.ErrNotFound without access.
	MarkRecipeCooked(userID, recipeID uuid.UUID) error
	// UpcomingEntries returns the next `limit` dated, not-yet-cooked entries across all
	// plans accessible to viewerID (own, family, shared; archived plans excluded), ordered
	// by the nearest scheduled_at. Feeds the dashboard "cooking soon" section.
	UpcomingEntries(viewerID uuid.UUID, limit int) ([]UpcomingEntry, error)

	// ShareMealPlan grants sharedWithID access to a meal plan owned by ownerID.
	// created is true for a brand-new grant, false when an existing grant was updated.
	ShareMealPlan(ownerID, mealPlanID, sharedWithID uuid.UUID, permission string) (created bool, err error)
	// UnshareMealPlan revokes a grant (no-op if absent).
	UnshareMealPlan(ownerID, mealPlanID, sharedWithID uuid.UUID) error
	// ListMealPlanShares lists the recipients a meal plan is shared with (owner-scoped).
	ListMealPlanShares(ownerID, mealPlanID uuid.UUID) ([]MealPlanShare, error)
	// ListMealPlanAuthors lists the distinct owners of the plans the viewer can access,
	// each with a count. Powers the "filter by author" multiselect.
	ListMealPlanAuthors(viewerID uuid.UUID) ([]dbutils.Author, error)

	// --- Meal-plan family grants ---
	//
	// A family grant is always edit-strength, so unlike the user-facing shares it
	// carries no permission column.

	// ListMealPlanFamilyShares lists the family groups a plan is shared with (owner-scoped).
	ListMealPlanFamilyShares(ownerID, mealPlanID uuid.UUID) ([]uuid.UUID, error)
	// ShareMealPlanWithFamily grants one family group access to a plan (idempotent).
	// The caller must have verified ownerID belongs to familyGroupID.
	ShareMealPlanWithFamily(ownerID, mealPlanID, familyGroupID uuid.UUID) (created bool, err error)
	// UnshareMealPlanFromFamily revokes a family grant (no-op if absent).
	UnshareMealPlanFromFamily(ownerID, mealPlanID, familyGroupID uuid.UUID) error
	// SetMealPlanFamilyShares replaces a plan's family grants with exactly familyIDs.
	SetMealPlanFamilyShares(ownerID, mealPlanID uuid.UUID, familyIDs []uuid.UUID) error

	// --- Shopping lists ---

	CreateShoppingList(userID uuid.UUID, input ShoppingListInput) (uuid.UUID, error)
	// ListShoppingLists returns a unified list of shopping lists accessible to viewerID
	// (own, family, and explicitly shared), filtered by filter.Archived and optionally by
	// filter.Sources (nil/empty = all). Each list carries Source, OwnerEmail, OwnerName,
	// Permission and PrivateRecipeCount.
	ListShoppingLists(viewerID uuid.UUID, filter ShoppingListListFilter) ([]ShoppingList, error)
	GetShoppingList(actorID, id uuid.UUID) (ShoppingListDetail, bool, error)
	UpdateShoppingList(ownerID, id uuid.UUID, input ShoppingListInput) error
	DeleteShoppingList(ownerID, id uuid.UUID) error
	// SetShoppingListArchived archives (archived=true) or restores (archived=false) a
	// list (owner only). Idempotent. Returns ErrShoppingListNotFound when absent/not
	// owned, and ErrShoppingListNameConflict when restoring collides with an active
	// same-name list.
	SetShoppingListArchived(ownerID, id uuid.UUID, archived bool) error

	// AddShoppingListItem appends one item (edit access required).
	AddShoppingListItem(actorID, listID uuid.UUID, input ShoppingListItemInput) (uuid.UUID, error)
	// AddShoppingListItems appends several items in one call (edit access required),
	// used by the recipe/meal-plan generators. Returns the number inserted.
	AddShoppingListItems(actorID, listID uuid.UUID, items []ShoppingListItemInput) (int, error)
	// UpdateShoppingListItem applies a partial update to an item (edit access required),
	// e.g. toggling Checked.
	UpdateShoppingListItem(actorID, listID, itemID uuid.UUID, patch ShoppingListItemPatch) error
	// RemoveShoppingListItem removes an item (edit access required).
	RemoveShoppingListItem(actorID, listID, itemID uuid.UUID) error
	// RemoveShoppingListItemsByRecipe removes every item of a list that was generated
	// from the given recipe (edit access required). Returns the number removed.
	RemoveShoppingListItemsByRecipe(actorID, listID, recipeID uuid.UUID) (int, error)

	ShareShoppingList(ownerID, listID, sharedWithID uuid.UUID, permission string) (created bool, err error)
	UnshareShoppingList(ownerID, listID, sharedWithID uuid.UUID) error
	ListShoppingListShares(ownerID, listID uuid.UUID) ([]ShoppingListShare, error)
	// ListShoppingListAuthors is the shopping-list mirror of ListMealPlanAuthors.
	ListShoppingListAuthors(viewerID uuid.UUID) ([]dbutils.Author, error)

	// --- Shopping-list family grants (mirror of the meal-plan family grants) ---

	// ListShoppingListFamilyShares lists the family groups a list is shared with.
	ListShoppingListFamilyShares(ownerID, listID uuid.UUID) ([]uuid.UUID, error)
	// ShareShoppingListWithFamily grants one family group access to a list (idempotent).
	ShareShoppingListWithFamily(ownerID, listID, familyGroupID uuid.UUID) (created bool, err error)
	// UnshareShoppingListFromFamily revokes a family grant (no-op if absent).
	UnshareShoppingListFromFamily(ownerID, listID, familyGroupID uuid.UUID) error
	// SetShoppingListFamilyShares replaces a list's family grants with exactly familyIDs.
	SetShoppingListFamilyShares(ownerID, listID uuid.UUID, familyIDs []uuid.UUID) error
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
