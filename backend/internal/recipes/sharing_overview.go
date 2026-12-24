package recipes

import "github.com/google/uuid"

// The "sharing overview" is the recipient-axis mirror of the per-entity share lists: instead
// of "who can see THIS recipe", it answers "what does THIS person / family see of mine, and
// through which grant". It is a read-only aggregation over the recipe/notebook/collection
// share tables, the meal-plan and shopping-list ones, and the family-grant tables — no table
// of its own. Archived plans and lists are left out: recipients do not see them.

// SharingOverview is the top-level supervision payload for an owner: every user and every
// family group that reaches at least one of the owner's recipes or collections, each with a
// tally of how they reach it. Drill into a row with SharingWithUser / SharingWithFamily.
type SharingOverview struct {
	Recipients []SharingRecipient `json:"recipients"`
	Families   []SharingFamily    `json:"families"`
}

// SharingRecipient summarises what one user reaches through the owner's user-to-user grants.
// RecipeCount / CollectionCount count only the *direct* recipe- and collection-level grants;
// NotebookShared reports the catch-all whole-notebook grant separately, since it exposes every
// recipe without a per-recipe row. Permission is the strongest grant held (read < edit).
type SharingRecipient struct {
	UserID          uuid.UUID `json:"userId" db:"user_id"`
	Name            string    `json:"name" db:"name"`
	Email           string    `json:"email" db:"email"`
	RecipeCount     int64     `json:"recipeCount" db:"recipe_count"`
	CollectionCount int64     `json:"collectionCount" db:"collection_count"`
	MealPlanCount   int64     `json:"mealPlanCount" db:"meal_plan_count"`
	ShoppingCount   int64     `json:"shoppingListCount" db:"shopping_list_count"`
	NotebookShared  bool      `json:"notebookShared" db:"notebook_shared"`
	Permission      string    `json:"permission" db:"-"`
	PermRank        int       `json:"-" db:"perm_rank"`
}

// SharingFamily summarises what one family group reaches through the owner's family grants.
// Family grants carry no permission (recipes and collections: read, planning: edit), so there is no
// Permission field.
type SharingFamily struct {
	FamilyID        uuid.UUID `json:"familyId" db:"family_id"`
	Name            string    `json:"name" db:"name"`
	RecipeCount     int64     `json:"recipeCount" db:"recipe_count"`
	CollectionCount int64     `json:"collectionCount" db:"collection_count"`
	MealPlanCount   int64     `json:"mealPlanCount" db:"meal_plan_count"`
	ShoppingCount   int64     `json:"shoppingListCount" db:"shopping_list_count"`
	WishCount       int64     `json:"wishCount" db:"wish_count"`
}

// SharingItem is one recipe or collection a recipient reaches, tagged with the grant that
// grants it (the "reason"). Permission is empty for a family grant.
type SharingItem struct {
	ID         uuid.UUID `json:"id" db:"id"`
	Title      string    `json:"title" db:"title"`
	Permission string    `json:"permission,omitempty" db:"permission"`
}

// UserSharingDetail is the drill-down for one user recipient: every recipe and collection
// they reach, split by the grant that reaches it. A recipe listed under NotebookShared is
// reached because the whole notebook is shared — there is no per-recipe grant to revoke, so
// the UI must offer "stop sharing the notebook" rather than "unshare this recipe".
type UserSharingDetail struct {
	NotebookShared     bool          `json:"notebookShared"`
	NotebookPermission string        `json:"notebookPermission,omitempty"`
	Recipes            []SharingItem `json:"recipes"`
	Collections        []SharingItem `json:"collections"`
	MealPlans          []SharingItem `json:"mealPlans"`
	ShoppingLists      []SharingItem `json:"shoppingLists"`
}

// FamilySharingDetail is the drill-down for one family group.
type FamilySharingDetail struct {
	Recipes       []SharingItem `json:"recipes"`
	Collections   []SharingItem `json:"collections"`
	MealPlans     []SharingItem `json:"mealPlans"`
	ShoppingLists []SharingItem `json:"shoppingLists"`
	Wishes        []SharingItem `json:"wishes"`
}
