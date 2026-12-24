package recipes

//go:generate go tool mockgen -source=repository.go -destination=mocks/mock_repository.go -package=mocks

import (
	"sync"

	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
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

	// --- References (cuisine, tag) — user-scoped ---

	CreateReference(userID uuid.UUID, ref Reference) (uuid.UUID, error)
	ListReferences(userID uuid.UUID, kind string) ([]Reference, error)
	// ListAccessibleReferences returns the references of the given kind available to
	// userID across their family group — the union of every member's references,
	// deduplicated by normalized name (the viewer's own row wins, so its id/color are
	// theirs). Used to populate recipe filter/autocomplete UIs so a relative's tag is
	// selectable; matches the by-name expansion done in ListAccessibleRecipes. Falls
	// back to the viewer's own references when they are in no group.
	ListAccessibleReferences(userID uuid.UUID, kind string) ([]Reference, error)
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
	// IngredientThumbs returns the image of the first limit ingredients that have one, in
	// the order of ids.
	IngredientThumbs(ids []uuid.UUID, limit int) ([]IngredientThumb, error)
	// RecipeCovers returns the main image of the first limit recipes that have one, in the
	// order of ids. It checks no access: pass only recipes the viewer can read.
	RecipeCovers(ids []uuid.UUID, limit int) ([]CollectionCover, error)
	GetIngredientImage(id uuid.UUID) (IngredientImage, bool, error)
	DeleteIngredientImage(id uuid.UUID) (IngredientImage, error)

	CreateUtensilImage(img UtensilImage) error
	ListUtensilImages(utensilID uuid.UUID) ([]UtensilImage, error)
	GetUtensilImage(id uuid.UUID) (UtensilImage, bool, error)
	DeleteUtensilImage(id uuid.UUID) (UtensilImage, error)

	// LibraryHasImage reports whether an ingredient/utensil already has an image
	// (kind is LibraryIngredient or LibraryUtensil).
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
	// PatchRecipeImage applies a partial update (role, position) to one of the
	// user's recipe images. Returns the updated record. Returns
	// ErrRecipeImageNotFound if the image does not exist or belongs to another user.
	PatchRecipeImage(userID, id uuid.UUID, patch RecipeImagePatch) (RecipeImage, error)
	// CountRecipeMedia counts media rows for a recipe. When isVideo is true it counts
	// only role='video' entries; otherwise it counts all non-video roles.
	CountRecipeMedia(recipeID uuid.UUID, isVideo bool) (int, error)
	// TotalUserStorageBytes returns the sum of size_bytes for all media owned by userID.
	TotalUserStorageBytes(userID uuid.UUID) (int64, error)

	// --- Sharing (user → user) ---
	//
	// Grants target a specific registered user (sharedWithID) with a read/edit
	// permission. The effective permission on a recipe is the strongest of any
	// matching recipe-level and collection-level grant. Ownership never transfers.

	// ShareRecipe shares a single recipe (owned by ownerID) with sharedWithID. created is
	// true for a brand-new grant, false when an existing grant was updated (so callers
	// notify only on new shares). Returns ErrNotFound if the recipe is missing, deleted
	// or not owned. The recipient sees the recipe's note: access is the only gate.
	ShareRecipe(ownerID, recipeID, sharedWithID uuid.UUID, permission string) (created bool, err error)
	// UnshareRecipe revokes a single-recipe grant (no-op if absent).
	UnshareRecipe(ownerID, recipeID, sharedWithID uuid.UUID) error
	// ListRecipeShares lists the recipients a recipe is shared with (owner-scoped).
	ListRecipeShares(ownerID, recipeID uuid.UUID) ([]RecipeShare, error)

	// ListAccessibleRecipeAuthors lists the distinct owners of the recipes the viewer can
	// access (same scope as ListAccessibleRecipes), each with a count. Powers the
	// "filter by author" multiselect.
	ListAccessibleRecipeAuthors(viewerID uuid.UUID, sources []string, familyIDs []uuid.UUID) ([]dbutils.Author, error)
	// ListCollectionAuthors is the collections mirror of ListAccessibleRecipeAuthors.
	ListCollectionAuthors(viewerID uuid.UUID) ([]dbutils.Author, error)

	// --- Recipe family grants ---
	//
	// A family grant on a recipe is always read-only, so unlike the user-facing shares it
	// carries no permission column.

	// ListRecipeFamilyShares lists the family groups a recipe is shared with (owner-scoped).
	ListRecipeFamilyShares(ownerID, recipeID uuid.UUID) ([]uuid.UUID, error)
	// ShareRecipeWithFamily grants one family group access to a recipe (idempotent).
	// The caller must have verified ownerID belongs to familyGroupID.
	ShareRecipeWithFamily(ownerID, recipeID, familyGroupID uuid.UUID) (created bool, err error)
	// UnshareRecipeFromFamily revokes a family grant (no-op if absent).
	UnshareRecipeFromFamily(ownerID, recipeID, familyGroupID uuid.UUID) error
	// SetRecipeFamilyShares replaces a recipe's family grants with exactly familyIDs
	// (empty = private). The caller must have verified membership of every group.
	SetRecipeFamilyShares(ownerID, recipeID uuid.UUID, familyIDs []uuid.UUID) error

	// ShareNotebook shares the owner's whole notebook (current and future recipes)
	// with sharedWithID. includeNote controls whether recipes' private notes are
	// exposed. created is true for a brand-new grant, false when an existing grant was
	// updated.
	ShareNotebook(ownerID, sharedWithID uuid.UUID, permission string) (created bool, err error)
	// UnshareNotebook revokes a whole-notebook grant (no-op if absent).
	UnshareNotebook(ownerID, sharedWithID uuid.UUID) error
	// ListNotebookShares lists the recipients the owner's notebook is shared with.
	ListNotebookShares(ownerID uuid.UUID) ([]NotebookShare, error)

	// --- Sharing supervision (recipient-axis view) ---

	// SharingOverview aggregates every user and family group that reaches at least one of
	// the owner's recipes or collections, with per-recipient tallies. The recipient-axis
	// mirror of the per-entity share lists.
	SharingOverview(ownerID uuid.UUID) (SharingOverview, error)
	// SharingWithUser drills into one recipient: the recipes and collections they reach via
	// user-to-user grants, plus the whole-notebook flag.
	SharingWithUser(ownerID, recipientID uuid.UUID) (UserSharingDetail, error)
	// SharingWithFamily drills into one family group: the recipes and collections granted to it.
	SharingWithFamily(ownerID, familyID uuid.UUID) (FamilySharingDetail, error)

	// --- Bulk sharing (act on a selection) ---
	//
	// Each grants/revokes many entities × many recipients in one call. Entities the caller
	// does not own are skipped, not errors. The caller must have validated familyID membership.

	// BulkShareRecipes shares every recipe in recipeIDs with userIDs (at permission) and familyIDs.
	BulkShareRecipes(ownerID uuid.UUID, recipeIDs, userIDs, familyIDs []uuid.UUID, permission string) (BulkShareResult, error)
	// BulkUnshareRecipes revokes userIDs' and familyIDs' access to every recipe in recipeIDs.
	BulkUnshareRecipes(ownerID uuid.UUID, recipeIDs, userIDs, familyIDs []uuid.UUID) (BulkShareResult, error)
	// BulkShareCollections is the collections mirror of BulkShareRecipes.
	BulkShareCollections(ownerID uuid.UUID, collectionIDs, userIDs, familyIDs []uuid.UUID, permission string) (BulkShareResult, error)
	// BulkUnshareCollections is the collections mirror of BulkUnshareRecipes.
	BulkUnshareCollections(ownerID uuid.UUID, collectionIDs, userIDs, familyIDs []uuid.UUID) (BulkShareResult, error)

	// GetSharedRecipe returns a recipe the viewer can access (owner or shared) with
	// the viewer's effective permission. found is false when there is no access.
	GetSharedRecipe(viewerID, recipeID uuid.UUID) (RecipeWithRelations, string, bool, error)
	// ListSharedWithMe returns a filtered, sorted, paginated page of the recipes
	// shared with the viewer (recipe-, notebook- or collection-level), annotated with
	// the owner and effective permission, plus the total match count.
	ListSharedWithMe(viewerID uuid.UUID, filter ListFilter) ([]SharedRecipe, int64, error)
	// ListAccessibleRecipes returns a filtered, sorted, paginated page of every recipe
	// the viewer can access (owned + shared), deduplicated, plus the total match count.
	// excludeIDs drops recipes already used; a SortRandom sort shuffles the rows (used by
	// the randomizer). Non-owned rows have their private note blanked.
	ListAccessibleRecipes(viewerID uuid.UUID, filter ListFilter, excludeIDs []uuid.UUID) ([]RecipeWithRelations, int64, error)
	// CountAccessibleBySource counts the recipes the viewer can access, split by origin
	// (owned / family / explicitly shared) plus the total, for the dashboard KPIs.
	CountAccessibleBySource(viewerID uuid.UUID) (SourceCounts, error)
	// PatchShared applies a partial update on behalf of an editor holding an 'edit'
	// grant (or the owner). Returns ErrShareForbidden for a read-only recipient and
	// ErrNotFound when there is no accessible recipe.
	PatchShared(editorID, recipeID uuid.UUID, patch RecipePatch) error
	// CopyRecipe deep-copies an accessible recipe into the viewer's own collection
	// and returns the new id. Image blobs are copied separately by
	// imagesvc.CopyRecipe (which has storage access).
	// A copy of someone else's recipe stays linked to it, as a version.
	CopyRecipe(viewerID, recipeID uuid.UUID, private bool) (uuid.UUID, error)
	// RecipeVersions returns the original of a recipe (nil if none) and the versions made
	// from it, limited to what the viewer can open.
	RecipeVersions(viewerID, recipeID uuid.UUID) (*VersionRef, []VersionRef, error)

	// --- Named collections (folders) — user-scoped ---
	//
	// A collection is a user-owned, named folder grouping a subset of that user's
	// recipes (many-to-many). It can be shared with another user, granting access to
	// every recipe currently in it (see the sharing methods below).

	// CreateCollection creates a named collection for userID. Returns
	// ErrCollectionNameConflict if the user already has one with that name.
	CreateCollection(userID uuid.UUID, input CollectionInput) (uuid.UUID, error)
	// ListCollections returns a unified list of collections accessible to viewerID
	// (own, family, and explicitly shared), each annotated with its recipe count,
	// source, owner identity, permission and share counts. An optional Sources filter
	// restricts the result to one or more origins.
	ListCollections(viewerID uuid.UUID, filter CollectionListFilter) ([]Collection, int64, error)
	// GetCollection returns a single collection accessible to viewerID (as owner,
	// family member, or explicit share recipient), with the unified read-time fields
	// (OwnerEmail, OwnerName, Permission, SharedWithFamily, ShareCount). found is
	// false when the collection does not exist or the viewer has no access.
	GetCollection(viewerID, id uuid.UUID) (Collection, bool, error)
	// UpdateCollection renames / re-describes a collection. Returns ErrNotFound when
	// absent and ErrCollectionNameConflict on a duplicate name.
	UpdateCollection(userID, id uuid.UUID, input CollectionInput) error
	// DeleteCollection deletes a collection (its memberships and shares cascade).
	// Returns ErrNotFound when absent. Recipes themselves are never deleted.
	DeleteCollection(userID, id uuid.UUID) error
	// ListCollectionRecipes returns a filtered, sorted, paginated page of the recipes
	// in a collection accessible to viewerID (owner, family member, or explicit share
	// recipient), with note visibility enforced per grant. Returns ErrCollectionNotFound
	// when the collection does not exist or the viewer has no access.
	ListCollectionRecipes(viewerID, collectionID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error)
	// AddRecipeToCollection adds one of the user's recipes to one of the user's
	// collections (idempotent). Returns ErrNotFound if either is missing/not owned.
	AddRecipeToCollection(userID, collectionID, recipeID uuid.UUID) error
	// RemoveRecipeFromCollection removes a recipe from a collection (no-op if absent).
	// Returns ErrNotFound if the collection is missing/not owned.
	RemoveRecipeFromCollection(userID, collectionID, recipeID uuid.UUID) error

	// ShareCollection grants sharedWithID access to a collection owned by ownerID at
	// the given permission (read/edit) over every recipe currently in it. includeNote
	// controls whether recipes' private notes are exposed. created is true for a
	// brand-new grant, false when an existing grant was updated. Returns
	// ErrCollectionNotFound if the collection is missing/not owned.
	ShareCollection(ownerID, collectionID, sharedWithID uuid.UUID, permission string) (created bool, err error)
	// UnshareCollection revokes a collection grant (no-op if absent).
	UnshareCollection(ownerID, collectionID, sharedWithID uuid.UUID) error
	// ListCollectionShares lists the recipients a collection is shared with (owner-scoped).
	ListCollectionShares(ownerID, collectionID uuid.UUID) ([]CollectionShare, error)

	// --- Collection family grants (mirror of the recipe family grants) ---

	// ListCollectionFamilyShares lists the family groups a collection is shared with.
	ListCollectionFamilyShares(ownerID, collectionID uuid.UUID) ([]uuid.UUID, error)
	// ShareCollectionWithFamily grants one family group access to a collection (idempotent).
	ShareCollectionWithFamily(ownerID, collectionID, familyGroupID uuid.UUID) (created bool, err error)
	// UnshareCollectionFromFamily revokes a family grant (no-op if absent).
	UnshareCollectionFromFamily(ownerID, collectionID, familyGroupID uuid.UUID) error
	// SetCollectionFamilyShares replaces a collection's family grants with exactly familyIDs.
	SetCollectionFamilyShares(ownerID, collectionID uuid.UUID, familyIDs []uuid.UUID) error

	// --- Favorites ---
	//
	// A favorite is a personal marker on any recipe accessible to the user (own,
	// shared, or family). IsFavorite is set on all listing paths via markFavorites.

	// AddFavorite marks an accessible recipe as a favorite (idempotent).
	// Returns ErrNotFound if the recipe is missing, deleted or not accessible.
	AddFavorite(userID, recipeID uuid.UUID) error
	// RemoveFavorite unmarks a recipe as a favorite (no-op if absent).
	RemoveFavorite(userID, recipeID uuid.UUID) error
	// ListFavoriteRecipes returns a filtered, sorted, paginated page of the recipes
	// the user has favorited, plus the total match count.
	ListFavoriteRecipes(userID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error)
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
