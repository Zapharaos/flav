package recipes

import (
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Default and maximum page sizes for the list endpoint.
const (
	DefaultLimit = 25
	MaxLimit     = 200
)

// SortRandom is a special sort value (not a column) that shuffles the result rows.
// It is used by the randomizer to draw an arbitrary accessible recipe.
const SortRandom = "random"

// Sharing-state filter values for the owner's own list (?sharing=): "private" keeps only
// recipes NObody else can reach (no user share, no notebook share, no shared collection, no
// family grant) — the "did I forget to share this?" view — and "shared" keeps only the ones
// reachable by at least one other person, through any channel. Empty = no filter.
const (
	SharingStatePrivate = "private"
	SharingStateShared  = "shared"
)

// sortableColumns whitelists the columns a client may sort by, guarding against
// SQL injection through the sort parameter.
var sortableColumns = map[string]string{
	"createdAt":       "created_at",
	"title":           "title",
	"prepTimeMinutes": "prep_time_minutes",
	"cookTimeMinutes": "cook_time_minutes",
	"difficulty":      "difficulty",
	"status":          "status",
	"course":          "course",
}

// ListFilter holds every supported filter, sort and pagination option for the
// recipes list. All zero-value fields are treated as "no filter".
type ListFilter struct {
	Statuses     []string
	Difficulties []string
	PriceLevels  []string
	Courses      []string
	Diets        []string
	TagIDs       []uuid.UUID
	UtensilIDs   []uuid.UUID
	CuisineID    *uuid.UUID
	// cuisineIDs is an internal, family-expanded set of cuisine reference ids. When
	// non-empty it supersedes CuisineID in the predicates (matching ANY of them), so a
	// family member's homonym cuisine also matches. Populated only by
	// the listings beyond the own recipes via expandFamilyReferenceFilter; left nil elsewhere.
	cuisineIDs   []uuid.UUID
	NutriScores  []string
	GreenScores  []string
	MaxPrepTime  *int
	MinTotalTime *int
	MaxTotalTime *int
	MinCalories  *float64
	MaxCalories  *float64
	// FamilyPrivate filters on whether the recipe is shared with any family group at
	// all: nil = both, true = only recipes granted to no family ("private"), false =
	// only recipes granted to at least one. Most meaningful on the owner's own list
	// (others' private recipes are already excluded from the accessible scope).
	FamilyPrivate *bool
	// SharingState filters the owner's own list on whether the recipe is reachable by anyone
	// else at all, across every channel (user share, notebook share, shared collection, family
	// grant): "" = no filter, "private" = reachable by nobody, "shared" = reachable by someone.
	// Meaningful only on the owner's own list; ignored by the accessible/shared listings.
	SharingState string
	// Sources restricts ListAccessibleRecipes to one or more origins: "mine", "family",
	// "shared". Nil/empty means all. Ignored by other listing methods.
	Sources []string
	// FamilyIDs narrows the result to recipes shared with these family groups (the viewer
	// must belong to each). Empty = no narrowing. A non-empty value IMPLIES the family
	// source: Sources is ignored, see accessScope.
	FamilyIDs []uuid.UUID
	// AuthorIDs narrows the result to recipes owned by these users. Empty = every author.
	// Combines with the access scope: you only ever see an author's accessible recipes.
	AuthorIDs []uuid.UUID
	Search    string

	Limit   uint64
	Offset  uint64
	SortBy  string // API field name (see sortableColumns)
	SortDir string // "asc" or "desc"
}

// Normalize clamps pagination and resolves sort defaults.
func (f *ListFilter) Normalize() {
	if f.Limit == 0 {
		f.Limit = DefaultLimit
	}
	if f.Limit > MaxLimit {
		f.Limit = MaxLimit
	}
	if _, ok := sortableColumns[f.SortBy]; !ok && f.SortBy != SortRandom {
		f.SortBy = "createdAt"
	}
	if strings.ToLower(f.SortDir) != "asc" {
		f.SortDir = "desc"
	}
}

// orderBy returns the safe "column dir" ORDER BY clause. The SortRandom sentinel
// shuffles the rows (used by the randomizer) instead of ordering on a column.
func (f ListFilter) orderBy() string {
	if f.SortBy == SortRandom {
		return "random()"
	}
	col := sortableColumns[f.SortBy]
	if col == "" {
		col = "created_at"
	}
	return col + " " + f.SortDir
}

// conditions builds the WHERE conditions for the owner's own list/count/stats: the
// owner+not-deleted scope plus every active filter. The recipes table is assumed to
// be the primary (unaliased) table.
func (f ListFilter) conditions(userID uuid.UUID) sq.And {
	conds := sq.And{
		sq.Eq{"user_id": userID},
		sq.Eq{"deleted_at": nil},
	}
	return append(conds, f.predicates()...)
}

// predicates returns only the optional filter predicates (no owner/not-deleted
// scope), assuming the unaliased `recipes` table. Reusable by any recipe listing
// that scopes its rows differently (e.g. by collection membership or share grants),
// so the same filters apply everywhere recipes are listed.
func (f ListFilter) predicates() []sq.Sqlizer {
	var conds []sq.Sqlizer

	if len(f.Statuses) > 0 {
		conds = append(conds, sq.Eq{"status": f.Statuses})
	}
	if len(f.Difficulties) > 0 {
		conds = append(conds, sq.Eq{"difficulty": f.Difficulties})
	}
	if len(f.PriceLevels) > 0 {
		conds = append(conds, sq.Eq{"price_level": f.PriceLevels})
	}
	if len(f.Courses) > 0 {
		conds = append(conds, sq.Eq{"course": f.Courses})
	}
	if len(f.NutriScores) > 0 {
		conds = append(conds, sq.Eq{"nutri_score": f.NutriScores})
	}
	if len(f.GreenScores) > 0 {
		conds = append(conds, sq.Eq{"green_score": f.GreenScores})
	}
	if len(f.cuisineIDs) > 0 {
		// Family-expanded set: match any cuisine reference sharing the requested name.
		conds = append(conds, sq.Eq{"cuisine_id": f.cuisineIDs})
	} else if f.CuisineID != nil {
		conds = append(conds, sq.Eq{"cuisine_id": *f.CuisineID})
	}
	if f.MaxPrepTime != nil {
		conds = append(conds, sq.LtOrEq{"prep_time_minutes": *f.MaxPrepTime})
	}
	if f.MinTotalTime != nil {
		conds = append(conds, sq.GtOrEq{"(prep_time_minutes + cook_time_minutes + rest_time_minutes)": *f.MinTotalTime})
	}
	if f.MaxTotalTime != nil {
		conds = append(conds, sq.LtOrEq{"(prep_time_minutes + cook_time_minutes + rest_time_minutes)": *f.MaxTotalTime})
	}
	// Calories are per-serving and nullable; NULL (unknown) rows are excluded by these
	// comparisons, which is the desired behaviour for a bounded search.
	if f.MinCalories != nil {
		conds = append(conds, sq.GtOrEq{"calories_kcal": *f.MinCalories})
	}
	if f.MaxCalories != nil {
		conds = append(conds, sq.LtOrEq{"calories_kcal": *f.MaxCalories})
	}
	if f.FamilyPrivate != nil {
		// "Private" = no family grant at all.
		exists := "EXISTS (SELECT 1 FROM recipe_family_shares rfs WHERE rfs.recipe_id = recipes.id)"
		if *f.FamilyPrivate {
			conds = append(conds, sq.Expr("NOT "+exists))
		} else {
			conds = append(conds, sq.Expr(exists))
		}
	}
	if f.SharingState == SharingStatePrivate || f.SharingState == SharingStateShared {
		// "reachable by someone else" = any of: a single-recipe share, the owner's whole
		// notebook shared, this recipe living in a shared collection, a recipe family grant,
		// or this recipe living in a collection granted to a family. Never a draft.
		reachable := "(status <> '" + StatusDraft + "' AND (" +
			"EXISTS (SELECT 1 FROM " + shareTable + " rs WHERE rs.recipe_id = recipes.id)" +
			" OR EXISTS (SELECT 1 FROM " + notebookShareTable + " ns WHERE ns.owner_id = recipes.user_id)" +
			" OR EXISTS (SELECT 1 FROM " + recipeFamilyShareTable + " rfs WHERE rfs.recipe_id = recipes.id)" +
			" OR EXISTS (SELECT 1 FROM " + collectionItemTable + " ci JOIN " + collectionShareTable + " cs" +
			" ON cs.collection_id = ci.collection_id WHERE ci.recipe_id = recipes.id)" +
			" OR EXISTS (SELECT 1 FROM " + collectionItemTable + " ci JOIN " + collectionFamilyShareTable + " cfs" +
			" ON cfs.collection_id = ci.collection_id WHERE ci.recipe_id = recipes.id)" +
			"))"
		if f.SharingState == SharingStatePrivate {
			conds = append(conds, sq.Expr("NOT "+reachable))
		} else {
			conds = append(conds, sq.Expr(reachable))
		}
	}
	if len(f.AuthorIDs) > 0 {
		conds = append(conds, sq.Expr("user_id = ANY(?)", pq.Array(f.AuthorIDs)))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		like := "%" + s + "%"
		conds = append(conds, sq.Or{
			sq.Expr("unaccent(title) ILIKE unaccent(?)", like),
			sq.Expr("unaccent(description) ILIKE unaccent(?)", like),
			sq.Expr("unaccent(note) ILIKE unaccent(?)", like),
			sq.Expr("id IN (SELECT ri.recipe_id FROM recipe_ingredients ri"+
				" JOIN "+ingredientTable+" i ON i.id = ri.ingredient_id"+
				" WHERE unaccent(i.name) ILIKE unaccent(?))", like),
		})
	}
	if len(f.TagIDs) > 0 {
		conds = append(conds, linkSubquery("recipe_tag_links", "reference_id", f.TagIDs))
	}
	if len(f.UtensilIDs) > 0 {
		conds = append(conds, linkSubquery("recipe_utensil_links", "utensil_id", f.UtensilIDs))
	}
	// Diet filters are ANDed: a recipe must carry every requested diet (e.g. vegan
	// AND gluten-free), unlike tags which match any.
	for _, d := range f.Diets {
		conds = append(conds, sq.Expr(
			"id IN (SELECT recipe_id FROM "+dietLinkTable+" WHERE diet = ?)", d))
	}

	return conds
}

// linkSubquery builds an "id IN (SELECT recipe_id FROM <table> WHERE <col> IN (…))"
// condition matching recipes linked to any of the given ids. table/col are internal
// constants, never user input.
func linkSubquery(table, col string, ids []uuid.UUID) sq.Sqlizer {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return sq.Expr("id IN (SELECT recipe_id FROM "+table+" WHERE "+col+" IN ("+placeholders+"))", args...)
}
