package recipes

//go:generate go tool mockgen -source=repository.go -destination=mocks/mock_repository.go -package=mocks

import (
	"sync"

	"github.com/google/uuid"
)

// Repository is the persistence contract for recipes. Recipe and reference methods
// are scoped to a userID (a user only ever reads/mutates its own rows). The shared
// ingredient and utensil libraries are app-level: reads and resolve-create are open
// to any user, but Update/Delete are only ever called from admin-gated handlers.
type Repository interface {
	// --- Recipes ---

	Create(userID uuid.UUID, input RecipeInput) (uuid.UUID, error)
	Get(userID, id uuid.UUID) (RecipeWithRelations, bool, error)
	List(userID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error)
	Patch(userID, id uuid.UUID, patch RecipePatch) error
	// Delete soft-deletes a recipe (sets deleted_at). Returns ErrNotFound if the
	// recipe does not exist, is already deleted, or belongs to another user.
	Delete(userID, id uuid.UUID) error
	Stats(userID uuid.UUID, filter ListFilter) (Stats, error)

	// --- References (cuisine, category, tag) — user-scoped ---

	CreateReference(userID uuid.UUID, ref Reference) (uuid.UUID, error)
	ListReferences(userID uuid.UUID, kind string) ([]Reference, error)
	UpdateReference(userID uuid.UUID, ref Reference) error
	DeleteReference(userID, id uuid.UUID) error
	// ResolveReference returns the id of the user's reference of the given kind and
	// name (case-insensitive), creating it if it does not exist yet.
	ResolveReference(userID uuid.UUID, kind, name string) (uuid.UUID, error)

	// --- Shared ingredient library (app-level) ---

	ListIngredients(search string, limit uint64) ([]Ingredient, error)
	GetIngredient(id uuid.UUID) (Ingredient, bool, error)
	// CreateIngredient explicitly adds a new ingredient. Returns a unique-violation
	// error if one with the same name already exists.
	CreateIngredient(createdBy uuid.UUID, name string) (uuid.UUID, error)
	// ResolveIngredient returns the id of the ingredient named name (case-insensitive),
	// creating it (attributed to createdBy) if it does not exist yet.
	ResolveIngredient(createdBy uuid.UUID, name string) (uuid.UUID, error)
	UpdateIngredient(id uuid.UUID, name string) error // admin
	DeleteIngredient(id uuid.UUID) error              // admin

	CreateIngredientImage(img IngredientImage) error
	ListIngredientImages(ingredientID uuid.UUID) ([]IngredientImage, error)
	GetIngredientImage(id uuid.UUID) (IngredientImage, bool, error)
	DeleteIngredientImage(id uuid.UUID) (IngredientImage, error)

	CreateUtensilImage(img UtensilImage) error
	ListUtensilImages(utensilID uuid.UUID) ([]UtensilImage, error)
	GetUtensilImage(id uuid.UUID) (UtensilImage, bool, error)
	DeleteUtensilImage(id uuid.UUID) (UtensilImage, error)

	// LibraryHasImage reports whether an ingredient/utensil already has an image
	// (kind is LibraryIngredient or LibraryUtensil). Used to keep autofetch idempotent.
	LibraryHasImage(kind string, id uuid.UUID) (bool, error)

	// --- Shared utensil library (app-level) ---

	ListUtensils(search string, limit uint64) ([]Utensil, error)
	GetUtensil(id uuid.UUID) (Utensil, bool, error)
	CreateUtensil(createdBy uuid.UUID, name string) (uuid.UUID, error)
	ResolveUtensil(createdBy uuid.UUID, name string) (uuid.UUID, error)
	UpdateUtensil(id uuid.UUID, name string) error // admin
	DeleteUtensil(id uuid.UUID) error              // admin

	// --- Shared-library supervision (admin) ---

	// ListIngredientStats / ListUtensilStats list a library with per-entry recipe
	// usage (and image) counts, filtered and paginated. Returns the page and the
	// total match count.
	ListIngredientStats(f LibraryFilter) ([]LibraryStat, int64, error)
	ListUtensilStats(f LibraryFilter) ([]LibraryStat, int64, error)
	// GetIngredientStat / GetUtensilStat return a single entry with its counts.
	GetIngredientStat(id uuid.UUID) (LibraryStat, bool, error)
	GetUtensilStat(id uuid.UUID) (LibraryStat, bool, error)
	// CountIngredients / CountUtensils return the total number of library entries.
	CountIngredients() (int64, error)
	CountUtensils() (int64, error)
	// MergeIngredients / MergeUtensils reassign all recipe references from the source
	// entry to the target, then delete the source (deduplication).
	MergeIngredients(sourceID, targetID uuid.UUID) error
	MergeUtensils(sourceID, targetID uuid.UUID) error

	// --- Recipe images ---

	// CreateRecipeImage inserts image metadata, but only if the parent recipe exists,
	// is not deleted and belongs to img.UserID (and, when set, img.StepID belongs to
	// the recipe). Returns ErrNotFound otherwise.
	CreateRecipeImage(img RecipeImage) error
	ListRecipeImages(userID, recipeID uuid.UUID) ([]RecipeImage, error)
	GetRecipeImage(userID, id uuid.UUID) (RecipeImage, bool, error)
	// DeleteRecipeImage removes the metadata row and returns the deleted record so
	// the caller can delete the underlying blob. Returns ErrRecipeImageNotFound if
	// no matching image exists.
	DeleteRecipeImage(userID, id uuid.UUID) (RecipeImage, error)

	// --- Sharing (user → user) ---
	//
	// Grants target a specific registered user (sharedWithID) with a read/edit
	// permission. The effective permission on a recipe is the strongest of any
	// matching recipe-level and collection-level grant. Ownership never transfers.

	// ShareRecipe shares a single recipe (owned by ownerID) with sharedWithID.
	// Returns ErrNotFound if the recipe is missing, deleted or not owned by ownerID.
	ShareRecipe(ownerID, recipeID, sharedWithID uuid.UUID, permission string) error
	// UnshareRecipe revokes a single-recipe grant (no-op if absent).
	UnshareRecipe(ownerID, recipeID, sharedWithID uuid.UUID) error
	// ListRecipeShares lists the recipients a recipe is shared with (owner-scoped).
	ListRecipeShares(ownerID, recipeID uuid.UUID) ([]RecipeShare, error)

	// ShareCollection shares the owner's whole collection (current and future
	// recipes) with sharedWithID.
	ShareCollection(ownerID, sharedWithID uuid.UUID, permission string) error
	// UnshareCollection revokes a whole-collection grant (no-op if absent).
	UnshareCollection(ownerID, sharedWithID uuid.UUID) error
	// ListCollectionShares lists the recipients the owner's collection is shared with.
	ListCollectionShares(ownerID uuid.UUID) ([]CollectionShare, error)

	// GetSharedRecipe returns a recipe the viewer can access (owner or shared) with
	// the viewer's effective permission. found is false when there is no access.
	GetSharedRecipe(viewerID, recipeID uuid.UUID) (RecipeWithRelations, string, bool, error)
	// ListSharedWithMe lists every recipe shared with the viewer (recipe- or
	// collection-level), annotated with the owner and effective permission.
	ListSharedWithMe(viewerID uuid.UUID) ([]SharedRecipe, error)
	// PatchShared applies a partial update on behalf of an editor holding an 'edit'
	// grant (or the owner). Returns ErrShareForbidden for a read-only recipient and
	// ErrNotFound when there is no accessible recipe.
	PatchShared(editorID, recipeID uuid.UUID, patch RecipePatch) error
	// CopyRecipe deep-copies an accessible recipe into the viewer's own collection
	// and returns the new id. Image blobs are copied separately by
	// imagesvc.CopyRecipe (which has storage access).
	CopyRecipe(viewerID, recipeID uuid.UUID) (uuid.UUID, error)
}

var (
	_globalRepositoryMu sync.RWMutex
	_globalRepository   Repository
)

// R is used to access the global repository singleton
func R() Repository {
	_globalRepositoryMu.RLock()
	defer _globalRepositoryMu.RUnlock()

	repository := _globalRepository
	return repository
}

// ReplaceGlobals affect a new repository to the global repository singleton
func ReplaceGlobals(repository Repository) func() {
	_globalRepositoryMu.Lock()
	defer _globalRepositoryMu.Unlock()

	prev := _globalRepository
	_globalRepository = repository
	return func() { ReplaceGlobals(prev) }
}
