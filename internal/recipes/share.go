package recipes

import (
	"errors"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// Share permission levels.
const (
	// SharePermRead lets the recipient view the recipe and copy it into their own
	// collection, but not modify the original.
	SharePermRead = "read"
	// SharePermEdit additionally lets the recipient edit the original recipe
	// (collaborative editing). It never allows deleting or re-sharing.
	SharePermEdit = "edit"
	// permOwner is the internal effective permission returned for the owner of a
	// recipe. It is stronger than SharePermEdit and is never persisted.
	permOwner = "owner"
)

var validSharePermissions = map[string]struct{}{SharePermRead: {}, SharePermEdit: {}}

// IsValidSharePermission reports whether p is a persistable share permission.
func IsValidSharePermission(p string) bool {
	_, ok := validSharePermissions[p]
	return ok
}

// permissionRank maps a permission to a comparable strength (higher = stronger),
// used to combine several grants into a single effective permission.
func permissionRank(p string) int {
	switch p {
	case permOwner:
		return 3
	case SharePermEdit:
		return 2
	case SharePermRead:
		return 1
	default:
		return 0
	}
}

// permissionFromRank maps the SQL-computed rank (see ListSharedWithMe) back to a
// permission string. Only read/edit ranks are produced there.
func permissionFromRank(rank int) string {
	if rank >= 2 {
		return SharePermEdit
	}
	return SharePermRead
}

var (
	ErrShareEmailRequired     = errors.New("recipe-share-email-required")
	ErrSharePermissionInvalid = errors.New("recipe-share-permission-invalid")
	ErrShareUserNotFound      = errors.New("recipe-share-user-not-found")
	// ErrShareSelf is returned when a user tries to share with themselves.
	ErrShareSelf = errors.New("recipe-share-self")
	// ErrShareForbidden is returned when a recipient tries to edit a recipe they
	// only have read access to.
	ErrShareForbidden = errors.New("recipe-share-forbidden")
)

// RecipeShare is a single-recipe grant to a user. In owner-facing listings the
// SharedWith* fields carry the recipient's identity.
type RecipeShare struct {
	ID           uuid.UUID `json:"id" db:"id"`
	RecipeID     uuid.UUID `json:"recipeId" db:"recipe_id"`
	OwnerID      uuid.UUID `json:"ownerId" db:"owner_id"`
	SharedWithID uuid.UUID `json:"sharedWithId" db:"shared_with_id"`
	Permission   string    `json:"permission" db:"permission"`
	// IncludeNote reports whether this grant exposes the recipe's private note.
	IncludeNote bool `json:"includeNote" db:"include_note"`
	dbutils.ModelTimes

	SharedWithEmail string `json:"sharedWithEmail" db:"shared_with_email"`
	SharedWithName  string `json:"sharedWithName" db:"shared_with_name"`
}

// NotebookShare grants a user access to every recipe of an owner (current and
// future) — i.e. the owner's whole recipe book. In owner-facing listings the
// SharedWith* fields carry the recipient. (For sharing a named subset of recipes
// see CollectionShare in collection.go.)
type NotebookShare struct {
	ID           uuid.UUID `json:"id" db:"id"`
	OwnerID      uuid.UUID `json:"ownerId" db:"owner_id"`
	SharedWithID uuid.UUID `json:"sharedWithId" db:"shared_with_id"`
	Permission   string    `json:"permission" db:"permission"`
	// IncludeNote reports whether this grant exposes recipes' private notes.
	IncludeNote bool `json:"includeNote" db:"include_note"`
	dbutils.ModelTimes

	SharedWithEmail string `json:"sharedWithEmail" db:"shared_with_email"`
	SharedWithName  string `json:"sharedWithName" db:"shared_with_name"`
}

// SharedRecipe is a recipe accessible to a viewer through a share, annotated with
// the owner's identity and the viewer's effective permission on it.
type SharedRecipe struct {
	RecipeWithRelations
	OwnerEmail string `json:"ownerEmail"`
	OwnerName  string `json:"ownerName"`
	Permission string `json:"permission"`
}

// recipeToInput flattens a fully-loaded recipe back into a create payload, so a
// recipe can be copied into another user's collection via Create (which resolves
// every by-name reference/library entry under the new owner). Images are not
// carried over (their blobs belong to the original owner's storage).
func recipeToInput(rec RecipeWithRelations) RecipeInput {
	in := RecipeInput{
		Title:           rec.Title,
		Description:     rec.Description,
		Servings:        rec.Servings,
		PrepTimeMinutes: rec.PrepTimeMinutes,
		CookTimeMinutes: rec.CookTimeMinutes,
		RestTimeMinutes: rec.RestTimeMinutes,
		Difficulty:      rec.Difficulty,
		PriceLevel:      rec.PriceLevel,
		Course:          rec.Course,
		NutriScore:      rec.NutriScore,
		GreenScore:      rec.GreenScore,
		Nutrition:       rec.Nutrition,
		Status:          rec.Status,
		SourceLink:      rec.SourceLink,
		Note:            rec.Note,
		Diets:           append([]string(nil), rec.Diets...),
	}
	if rec.Cuisine != nil {
		in.Cuisine = rec.Cuisine.Name
	}
	for _, ing := range rec.Ingredients {
		in.Ingredients = append(in.Ingredients, IngredientInput{
			Name:     ing.Name,
			Quantity: ing.Quantity,
			Unit:     ing.Unit,
			Note:     ing.Note,
		})
	}
	for _, u := range rec.Utensils {
		in.Utensils = append(in.Utensils, UtensilInput{Name: u.Name, Note: u.Note})
	}
	for _, s := range rec.Steps {
		in.Steps = append(in.Steps, StepInput{
			Title:           s.Title,
			Instruction:     s.Instruction,
			DurationMinutes: s.DurationMinutes,
		})
	}
	for _, c := range rec.Categories {
		in.Categories = append(in.Categories, c.Name)
	}
	for _, t := range rec.Tags {
		in.Tags = append(in.Tags, t.Name)
	}
	return in
}
