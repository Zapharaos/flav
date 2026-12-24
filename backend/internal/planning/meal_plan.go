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
	// ErrMealPlanNameRequired is returned when a meal-plan payload has no name.
	ErrMealPlanNameRequired = errors.New("meal-plan-name-required")
	// ErrMealPlanNameConflict is returned when a user already has a meal plan with the
	// same (case-insensitive) name.
	ErrMealPlanNameConflict = errors.New("meal-plan-name-conflict")
	// ErrMealPlanNotFound is returned when a meal plan does not exist or is not
	// accessible to the acting user.
	ErrMealPlanNotFound = errors.New("meal-plan-not-found")
	// ErrMealPlanEntryEmpty is returned when an entry has neither a recipe nor a label.
	ErrMealPlanEntryEmpty = errors.New("meal-plan-entry-empty")
	// ErrMealPlanEntryNotFound is returned when an entry does not exist in the plan.
	ErrMealPlanEntryNotFound = errors.New("meal-plan-entry-not-found")
	// ErrMealPlanEntryServingsInvalid is returned when an entry's servings override is
	// set but not strictly positive.
	ErrMealPlanEntryServingsInvalid = errors.New("meal-plan-entry-servings-invalid")
)

// MealPlan is a user-owned, named, ordered list of entries. EntryCount is derived at
// read time and never persisted. FirstScheduledAt / LastScheduledAt are the min/max
// scheduled_at across the plan's entries (nil when no entry is scheduled), also derived
// at read time. ArchivedAt is nil for an active plan and carries the archival time
// otherwise (archiving is owner-only; archived plans are hidden from the default listing).
// OwnerEmail/OwnerName/Permission are populated by list and detail queries.
// PrivateRecipeCount is the number of entries whose recipe is marked family_private by
// someone other than the viewer — those entries appear as inaccessible to family members.
type MealPlan struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	UserID      uuid.UUID  `json:"userId" db:"user_id"`
	Name        string     `json:"name" db:"name"`
	Description string     `json:"description" db:"description"`
	ArchivedAt  *time.Time `json:"archivedAt,omitempty" db:"archived_at"`
	// FamilyIDs are the family groups this plan is shared with. Populated on the
	// owner's own reads only (GetMealPlan); empty for other viewers.
	FamilyIDs []uuid.UUID `json:"familyIds" db:"-"`
	// Source indicates the origin in a unified listing: "mine", "family", or "shared".
	Source string `json:"source" db:"-"`
	dbutils.ModelTimes

	EntryCount         int        `json:"entryCount" db:"entry_count"`
	FirstScheduledAt   *time.Time `json:"firstScheduledAt,omitempty" db:"first_scheduled_at"`
	LastScheduledAt    *time.Time `json:"lastScheduledAt,omitempty" db:"last_scheduled_at"`
	OwnerEmail         string     `json:"ownerEmail" db:"owner_email"`
	OwnerName          string     `json:"ownerName" db:"owner_name"`
	Permission         string     `json:"permission" db:"permission"`
	PrivateRecipeCount int        `json:"privateRecipeCount" db:"private_recipe_count"`
	// SharedWithFamily is true when the plan is granted to at least one family group the
	// viewer belongs to.
	SharedWithFamily bool `json:"sharedWithFamily" db:"shared_with_family"`
	// ShareCount is the number of explicit (non-family) shares on this plan.
	ShareCount int `json:"shareCount" db:"share_count"`
	// FamilyShares names the family groups this plan is shared with, restricted to the
	// groups the viewer belongs to: for the owner that is every grant, for anyone else it
	// is the groups through which they reach the plan. Lets a listing answer "shared with
	// which family?" without a request per row.
	FamilyShares []family.GroupRef `json:"familyShares" db:"-"`
	// SharedWith previews the explicit recipients, owner-only and capped at
	// dbutils.SharedWithPreviewLimit — pair it with ShareCount for the real total. Empty
	// for a non-owner: a recipient does not get to enumerate the other recipients.
	SharedWith []dbutils.ShareRecipient `json:"sharedWith" db:"-"`

	// Raw json_agg columns backing the two fields above; decoded by decodeShareSummary.
	FamilySharesRaw []byte `json:"-" db:"family_shares"`
	SharedWithRaw   []byte `json:"-" db:"shared_with"`
}

// MealPlanListFilter holds the filters for the unified ListMealPlans query.
type MealPlanListFilter struct {
	// Archived selects between active (false) and archived (true) plans.
	Archived bool
	// Sources filters by origin; nil/empty returns all (mine + family + shared).
	Sources []string
	// FamilyIDs narrows the result to plans granted to these family groups (the viewer
	// must belong to each). A non-empty value IMPLIES the family source.
	FamilyIDs []uuid.UUID
	// AuthorIDs narrows the result to plans owned by these users.
	AuthorIDs []uuid.UUID
}

// MealPlanEntry is one line of a meal plan: either a reference to a recipe accessible to
// the plan owner (RecipeID set, owned or shared) or free text (Label). RecipeTitle is
// denormalized from the linked recipe at read time; when RecipeAccessible is false the
// viewer cannot see the recipe (it is family_private to another member) and RecipeTitle
// is blank. Cooked is a shared checkbox and ScheduledAt, when set, is the planned time.
// Entries are ordered by ScheduledAt (dated first; undated last by CreatedAt). Servings,
// when set, overrides the recipe's own servings for shopping-list scaling.
type MealPlanEntry struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	MealPlanID  uuid.UUID  `json:"mealPlanId" db:"meal_plan_id"`
	RecipeID    *uuid.UUID `json:"recipeId,omitempty" db:"recipe_id"`
	Label       string     `json:"label" db:"label"`
	Cooked      bool       `json:"cooked" db:"cooked"`
	ScheduledAt *time.Time `json:"scheduledAt,omitempty" db:"scheduled_at"`
	Servings    *int       `json:"servings,omitempty" db:"servings"`
	dbutils.ModelTimes

	RecipeTitle string `json:"recipeTitle,omitempty" db:"recipe_title"`
	// RecipeAccessible is true when the entry has no recipe (free-text label) or when
	// the linked recipe is visible to the current viewer. False means the recipe is
	// family_private to another member — the UI should show a placeholder.
	RecipeAccessible bool `json:"recipeAccessible" db:"recipe_accessible"`
}

// UpcomingEntry is a single dated meal-plan entry surfaced across all of a viewer's
// accessible (own, family, shared) active plans, ordered by the nearest ScheduledAt. It
// powers the dashboard "cooking soon" feed and only carries the fields that feed serves;
// it is never persisted. RecipeAccessible mirrors MealPlanEntry: false means the linked
// recipe is family_private to another member and RecipeTitle is blank.
type UpcomingEntry struct {
	EntryID          uuid.UUID  `json:"entryId" db:"entry_id"`
	MealPlanID       uuid.UUID  `json:"mealPlanId" db:"meal_plan_id"`
	MealPlanName     string     `json:"mealPlanName" db:"meal_plan_name"`
	RecipeID         *uuid.UUID `json:"recipeId,omitempty" db:"recipe_id"`
	RecipeTitle      string     `json:"recipeTitle,omitempty" db:"recipe_title"`
	RecipeAccessible bool       `json:"recipeAccessible" db:"recipe_accessible"`
	Label            string     `json:"label" db:"label"`
	ScheduledAt      time.Time  `json:"scheduledAt" db:"scheduled_at"`
	Servings         *int       `json:"servings,omitempty" db:"servings"`
}

// MealPlanInput is the create/update payload for a meal plan.
type MealPlanInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// FamilyIDs are the family groups this plan is shared with. Omit (null) on create to
	// use the families the owner shares with by default; send [] to keep it private. On
	// update, null leaves the current grants untouched.
	FamilyIDs *[]uuid.UUID `json:"familyIds" swaggertype:"array,string"`
}

// Normalize trims surrounding whitespace before validation/persistence.
func (in *MealPlanInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
}

// IsValid checks the meal-plan payload.
func (in MealPlanInput) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrMealPlanNameRequired
	}
	return true, nil
}

// MealPlanEntryInput is the create/update payload for a single entry. RecipeID, when
// set, must reference a recipe accessible to the plan owner (owned or shared); otherwise
// Label carries the free text. ScheduledAt is optional and sets/clears the planned time
// authoritatively (a full update with a nil ScheduledAt clears it); it also drives
// ordering. Servings is the optional number of persons for this entry (nil = the recipe's
// own servings); a full update with a nil Servings clears the override. Cooked is not part
// of this payload — it is a status toggled via MealPlanEntryPatch and preserved across
// structural edits. There is no manual position field.
type MealPlanEntryInput struct {
	RecipeID    *uuid.UUID `json:"recipeId"`
	Label       string     `json:"label"`
	ScheduledAt *time.Time `json:"scheduledAt"`
	Servings    *int       `json:"servings"`
}

// Normalize trims the label.
func (in *MealPlanEntryInput) Normalize() {
	in.Label = strings.TrimSpace(in.Label)
}

// IsValid requires an entry to carry either a recipe or a non-empty label. ScheduledAt
// stays optional; Servings, when set, must be strictly positive.
func (in MealPlanEntryInput) IsValid() (bool, error) {
	if in.RecipeID == nil && in.Label == "" {
		return false, ErrMealPlanEntryEmpty
	}
	if in.Servings != nil && *in.Servings <= 0 {
		return false, ErrMealPlanEntryServingsInvalid
	}
	return true, nil
}

// MealPlanEntryPatch is a partial status update for an entry: a nil field is left
// unchanged. It is the lightweight path that lets an owner or edit-recipient tick the
// Cooked checkbox or nudge ScheduledAt without re-sending the whole entry. Note:
// ScheduledAt cannot be cleared back to NULL through a patch (nil means "unchanged");
// use a full UpdateMealPlanEntry with a nil ScheduledAt to clear it.
type MealPlanEntryPatch struct {
	Cooked      *bool      `json:"cooked"`
	ScheduledAt *time.Time `json:"scheduledAt"`
}

// MealPlanShare grants a user read/edit access to a meal plan. In owner-facing
// listings the SharedWith* fields carry the recipient.
type MealPlanShare struct {
	ID           uuid.UUID `json:"id" db:"id"`
	MealPlanID   uuid.UUID `json:"mealPlanId" db:"meal_plan_id"`
	OwnerID      uuid.UUID `json:"ownerId" db:"owner_id"`
	SharedWithID uuid.UUID `json:"sharedWithId" db:"shared_with_id"`
	Permission   string    `json:"permission" db:"permission"`
	dbutils.ModelTimes

	SharedWithEmail string `json:"sharedWithEmail" db:"shared_with_email"`
	SharedWithName  string `json:"sharedWithName" db:"shared_with_name"`
}

// MealPlanDetail is a meal plan with its ordered entries. OwnerEmail, OwnerName,
// Permission and PrivateRecipeCount are inherited from the embedded MealPlan.
type MealPlanDetail struct {
	MealPlan
	Entries []MealPlanEntry `json:"entries"`
}
