package recipes

import (
	"errors"

	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// Difficulty levels ("facilité").
const (
	DifficultyEasy   = "easy"
	DifficultyMedium = "medium"
	DifficultyHard   = "hard"
)

// Price levels ("indicatif de prix").
const (
	PriceLow    = "low"
	PriceMedium = "medium"
	PriceHigh   = "high"
)

// Recipe workflow statuses.
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusArchived  = "archived"
)

// Courses ("type de plat"). A single, closed classification; empty means unset.
const (
	CourseAperitif  = "aperitif"
	CourseStarter   = "starter"
	CourseMain      = "main"
	CourseDessert   = "dessert"
	CourseSide      = "side"
	CourseDrink     = "drink"
	CourseBreakfast = "breakfast"
	CourseSnack     = "snack"
)

// Diets: a controlled, multi-valued dietary vocabulary (kept fixed, not free tags,
// so dietary filtering is reliable).
const (
	DietVegan       = "vegan"
	DietVegetarian  = "vegetarian"
	DietPescatarian = "pescatarian"
	DietMeat        = "meat"
	DietFish        = "fish"
	DietSeafood     = "seafood"
	DietGlutenFree  = "gluten_free"
	DietDairyFree   = "dairy_free"
)

// Courses is the canonical, ordered list of meal-role values (the empty "unset"
// value is accepted too but not listed here). This is the SINGLE SOURCE OF TRUTH:
// course validation and the MCP `recipe_vocabulary` tool both derive from it. The
// database CHECK constraint `recipes_course_check` (see the migration
// 20260705030000_add_recipe_course_and_diet.sql) mirrors this list and must be kept
// in sync — TestCourseDietVocabularyMatchesDB enforces that against the live schema.
var Courses = []string{
	CourseAperitif, CourseStarter, CourseMain, CourseDessert,
	CourseSide, CourseDrink, CourseBreakfast, CourseSnack,
}

// Diets is the canonical, ordered list of dietary labels — the single source of
// truth (see Courses). Mirrored by the `recipe_diet_links_diet_check` CHECK.
var Diets = []string{
	DietVegan, DietVegetarian, DietPescatarian, DietMeat,
	DietFish, DietSeafood, DietGlutenFree, DietDairyFree,
}

// newSet builds a lookup set from a list of allowed values.
func newSet(items ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, i := range items {
		set[i] = struct{}{}
	}
	return set
}

var (
	validDifficulties = map[string]struct{}{DifficultyEasy: {}, DifficultyMedium: {}, DifficultyHard: {}}
	validPriceLevels  = map[string]struct{}{PriceLow: {}, PriceMedium: {}, PriceHigh: {}}
	validStatuses     = map[string]struct{}{StatusDraft: {}, StatusPublished: {}, StatusArchived: {}}
	// validScores accepts an empty value (unset) plus the A–E letters.
	validScores = map[string]struct{}{"": {}, "A": {}, "B": {}, "C": {}, "D": {}, "E": {}}
	// validCourses / validDiets are derived from the canonical slices above; course
	// additionally accepts "" (unset).
	validCourses = newSet(append([]string{""}, Courses...)...)
	validDiets   = newSet(Diets...)
)

func IsValidDifficulty(s string) bool { _, ok := validDifficulties[s]; return ok }
func IsValidPriceLevel(s string) bool { _, ok := validPriceLevels[s]; return ok }
func IsValidStatus(s string) bool     { _, ok := validStatuses[s]; return ok }
func IsValidScore(s string) bool      { _, ok := validScores[s]; return ok }
func IsValidCourse(s string) bool     { _, ok := validCourses[s]; return ok }
func IsValidDiet(s string) bool       { _, ok := validDiets[s]; return ok }

var (
	ErrNotFound          = errors.New("recipe-not-found")
	ErrTitleRequired     = errors.New("recipe-title-required")
	ErrDifficultyInvalid = errors.New("recipe-difficulty-invalid")
	ErrPriceInvalid      = errors.New("recipe-price-level-invalid")
	ErrStatusInvalid     = errors.New("recipe-status-invalid")
	ErrScoreInvalid      = errors.New("recipe-score-invalid")
	ErrTimeNegative      = errors.New("recipe-time-negative")
	ErrReferenceNotOwned = errors.New("recipe-reference-not-found")
	ErrCourseInvalid     = errors.New("recipe-course-invalid")
	ErrDietInvalid       = errors.New("recipe-diet-invalid")
)

// Nutrition holds the per-serving nutritional values. Every field is nullable
// (nil = unknown, distinct from an explicit 0).
type Nutrition struct {
	CaloriesKcal  *float64 `json:"caloriesKcal,omitempty" db:"calories_kcal"`
	ProteinG      *float64 `json:"proteinG,omitempty" db:"protein_g"`
	CarbsG        *float64 `json:"carbsG,omitempty" db:"carbs_g"`
	FatG          *float64 `json:"fatG,omitempty" db:"fat_g"`
	SaturatedFatG *float64 `json:"saturatedFatG,omitempty" db:"saturated_fat_g"`
	SugarG        *float64 `json:"sugarG,omitempty" db:"sugar_g"`
	FiberG        *float64 `json:"fiberG,omitempty" db:"fiber_g"`
	SaltG         *float64 `json:"saltG,omitempty" db:"salt_g"`
}

// Recipe is a single recipe belonging to a user. TotalTimeMinutes is derived at
// read time (prep + cook + rest) and never persisted.
type Recipe struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	UserID      uuid.UUID  `json:"userId" db:"user_id"`
	Title       string     `json:"title" db:"title"`
	Description string     `json:"description" db:"description"`
	CuisineID   *uuid.UUID `json:"cuisineId,omitempty" db:"cuisine_id"`

	Servings        int `json:"servings" db:"servings"`
	PrepTimeMinutes int `json:"prepTimeMinutes" db:"prep_time_minutes"`
	CookTimeMinutes int `json:"cookTimeMinutes" db:"cook_time_minutes"`
	RestTimeMinutes int `json:"restTimeMinutes" db:"rest_time_minutes"`

	Difficulty string `json:"difficulty" db:"difficulty"`
	PriceLevel string `json:"priceLevel" db:"price_level"`
	Course     string `json:"course" db:"course" enums:"aperitif,starter,main,dessert,side,drink,breakfast,snack"`
	NutriScore string `json:"nutriScore" db:"nutri_score"`
	GreenScore string `json:"greenScore" db:"green_score"`

	Nutrition

	Status     string `json:"status" db:"status"`
	SourceLink string `json:"sourceLink" db:"source_link"`
	Note       string `json:"note" db:"note"`

	dbutils.ModelTimes

	// Derived, read-only field (not stored). Populated by fillComputed.
	TotalTimeMinutes int `json:"totalTimeMinutes" db:"-"`
}

// fillComputed derives the read-only indicators from the stored columns.
func (r *Recipe) fillComputed() {
	r.TotalTimeMinutes = r.PrepTimeMinutes + r.CookTimeMinutes + r.RestTimeMinutes
}

// Source values indicate where a recipe originates in a unified listing.
const (
	SourceMine   = "mine"
	SourceFamily = "family"
	SourceShared = "shared"
)

// RecipeWithRelations is a Recipe together with its ingredients, steps, utensils
// and tags. It is the shape returned by the read endpoints.
type RecipeWithRelations struct {
	Recipe
	Cuisine     *Reference         `json:"cuisine"`
	Ingredients []RecipeIngredient `json:"ingredients"`
	Utensils    []RecipeUtensil    `json:"utensils"`
	Steps       []RecipeStep       `json:"steps"`
	Tags        []Reference        `json:"tags"`
	Diets       []string           `json:"diets"`
	Images      []RecipeImage      `json:"images"`
	// IsFavorite reports whether the requesting user has favorited this recipe. It is
	// populated only on the owner's own reads (Get/List/favorites); other read paths
	// (shared, collection) leave it false.
	IsFavorite bool `json:"isFavorite"`
	// Source indicates the origin of the recipe in a unified listing: "mine", "family",
	// or "shared". Empty when the context makes the source implicit (e.g. single Get).
	Source string `json:"source,omitempty" db:"-"`
	// OwnerName is the display name (first + last) of the recipe's owner (UserID),
	// populated on the paginated list paths so a listing can show who owns each recipe.
	OwnerName string `json:"ownerName" db:"-"`
	// FamilyIDs are the family groups this recipe is shared with. Populated on the
	// owner's own reads only; empty for other viewers (a recipient has no business
	// knowing which other families the owner shared with).
	FamilyIDs []uuid.UUID `json:"familyIds" db:"-"`
}

// RecipeInput is the create payload. Cuisine/tags/utensils/ingredients are all
// addressed by name (created if missing); ingredients & utensils feed the shared
// libraries, tags/cuisine the user's references.
type RecipeInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Cuisine     string `json:"cuisine"`
	// FamilyIDs are the family groups this recipe is shared with. Omit (null) on create
	// to default to every family the author belongs to; send [] to keep it private. On
	// update, null leaves the current grants untouched — use [] to revoke them all.
	// Every id must be a group the author belongs to (validated in the handler).
	FamilyIDs *[]uuid.UUID `json:"familyIds" swaggertype:"array,string"`

	Servings        int `json:"servings"`
	PrepTimeMinutes int `json:"prepTimeMinutes"`
	CookTimeMinutes int `json:"cookTimeMinutes"`
	RestTimeMinutes int `json:"restTimeMinutes"`

	Difficulty string `json:"difficulty"`
	PriceLevel string `json:"priceLevel"`
	Course     string `json:"course" enums:"aperitif,starter,main,dessert,side,drink,breakfast,snack"`
	NutriScore string `json:"nutriScore"`
	GreenScore string `json:"greenScore"`

	Nutrition

	Status     string `json:"status"`
	SourceLink string `json:"sourceLink"`
	Note       string `json:"note"`

	Ingredients []IngredientInput `json:"ingredients"`
	Utensils    []UtensilInput    `json:"utensils"`
	Steps       []StepInput       `json:"steps"`
	Tags        []string          `json:"tags"`
	Diets       []string          `json:"diets" enums:"vegan,vegetarian,pescatarian,meat,fish,seafood,gluten_free,dairy_free"`
}

// Normalize applies defaults (difficulty, price level, status) before validation.
func (in *RecipeInput) Normalize() {
	if in.Difficulty == "" {
		in.Difficulty = DifficultyEasy
	}
	if in.PriceLevel == "" {
		in.PriceLevel = PriceLow
	}
	if in.Status == "" {
		in.Status = StatusDraft
	}
}

// IsValid checks the create payload.
func (in RecipeInput) IsValid() (bool, error) {
	if in.Title == "" {
		return false, ErrTitleRequired
	}
	if !IsValidDifficulty(in.Difficulty) {
		return false, ErrDifficultyInvalid
	}
	if !IsValidPriceLevel(in.PriceLevel) {
		return false, ErrPriceInvalid
	}
	if !IsValidStatus(in.Status) {
		return false, ErrStatusInvalid
	}
	if !IsValidScore(in.NutriScore) || !IsValidScore(in.GreenScore) {
		return false, ErrScoreInvalid
	}
	if !IsValidCourse(in.Course) {
		return false, ErrCourseInvalid
	}
	if !areValidDiets(in.Diets) {
		return false, ErrDietInvalid
	}
	if in.PrepTimeMinutes < 0 || in.CookTimeMinutes < 0 || in.RestTimeMinutes < 0 || in.Servings < 0 {
		return false, ErrTimeNegative
	}
	return true, nil
}

// areValidDiets reports whether every entry is a known diet.
func areValidDiets(diets []string) bool {
	for _, d := range diets {
		if !IsValidDiet(d) {
			return false
		}
	}
	return true
}

// RecipePatch is the partial-update payload. Every field is an Optional: an omitted
// field is left untouched, an explicit value updates it. Reference/library and
// child collections replace the whole set when present.
type RecipePatch struct {
	Title       utils.Optional[string] `json:"title" swaggertype:"string"`
	Description utils.Optional[string] `json:"description" swaggertype:"string"`
	Cuisine     utils.Optional[string] `json:"cuisine" swaggertype:"string"`

	Servings        utils.Optional[int] `json:"servings" swaggertype:"integer"`
	PrepTimeMinutes utils.Optional[int] `json:"prepTimeMinutes" swaggertype:"integer"`
	CookTimeMinutes utils.Optional[int] `json:"cookTimeMinutes" swaggertype:"integer"`
	RestTimeMinutes utils.Optional[int] `json:"restTimeMinutes" swaggertype:"integer"`

	Difficulty utils.Optional[string] `json:"difficulty" swaggertype:"string"`
	PriceLevel utils.Optional[string] `json:"priceLevel" swaggertype:"string"`
	Course     utils.Optional[string] `json:"course" swaggertype:"string"`
	NutriScore utils.Optional[string] `json:"nutriScore" swaggertype:"string"`
	GreenScore utils.Optional[string] `json:"greenScore" swaggertype:"string"`

	CaloriesKcal  utils.Optional[*float64] `json:"caloriesKcal" swaggertype:"number"`
	ProteinG      utils.Optional[*float64] `json:"proteinG" swaggertype:"number"`
	CarbsG        utils.Optional[*float64] `json:"carbsG" swaggertype:"number"`
	FatG          utils.Optional[*float64] `json:"fatG" swaggertype:"number"`
	SaturatedFatG utils.Optional[*float64] `json:"saturatedFatG" swaggertype:"number"`
	SugarG        utils.Optional[*float64] `json:"sugarG" swaggertype:"number"`
	FiberG        utils.Optional[*float64] `json:"fiberG" swaggertype:"number"`
	SaltG         utils.Optional[*float64] `json:"saltG" swaggertype:"number"`

	Status     utils.Optional[string] `json:"status" swaggertype:"string"`
	SourceLink utils.Optional[string] `json:"sourceLink" swaggertype:"string"`
	Note       utils.Optional[string] `json:"note" swaggertype:"string"`
	// FamilyIDs replaces the recipe's family grants when present ([] revokes them all).
	FamilyIDs utils.Optional[[]uuid.UUID] `json:"familyIds" swaggertype:"array,string"`

	Ingredients utils.Optional[[]IngredientInput] `json:"ingredients" swaggertype:"array,object"`
	Utensils    utils.Optional[[]UtensilInput]    `json:"utensils" swaggertype:"array,object"`
	Steps       utils.Optional[[]StepInput]       `json:"steps" swaggertype:"array,object"`
	Tags        utils.Optional[[]string]          `json:"tags" swaggertype:"array,string"`
	Diets       utils.Optional[[]string]          `json:"diets" swaggertype:"array,string"`
}

// IsValid validates the subset of fields provided in a patch. NOT NULL enum columns
// reject an explicit empty value here.
func (p RecipePatch) IsValid() (bool, error) {
	if p.Difficulty.Present && !IsValidDifficulty(p.Difficulty.Value) {
		return false, ErrDifficultyInvalid
	}
	if p.PriceLevel.Present && !IsValidPriceLevel(p.PriceLevel.Value) {
		return false, ErrPriceInvalid
	}
	if p.Status.Present && !IsValidStatus(p.Status.Value) {
		return false, ErrStatusInvalid
	}
	if p.NutriScore.Present && !IsValidScore(p.NutriScore.Value) {
		return false, ErrScoreInvalid
	}
	if p.GreenScore.Present && !IsValidScore(p.GreenScore.Value) {
		return false, ErrScoreInvalid
	}
	if p.Course.Present && !IsValidCourse(p.Course.Value) {
		return false, ErrCourseInvalid
	}
	if p.Diets.Present && !areValidDiets(p.Diets.Value) {
		return false, ErrDietInvalid
	}
	for _, v := range []utils.Optional[int]{p.Servings, p.PrepTimeMinutes, p.CookTimeMinutes, p.RestTimeMinutes} {
		if v.Present && v.Value < 0 {
			return false, ErrTimeNegative
		}
	}
	return true, nil
}

// SourceCounts is the number of recipes a viewer can access, split by origin. Mine are
// owned, Family are family-shared (non-private) recipes of co-members, Shared are those
// explicitly shared with the viewer; Total is their sum. Feeds the dashboard KPIs.
type SourceCounts struct {
	Mine   int64 `json:"mine"`
	Family int64 `json:"family"`
	Shared int64 `json:"shared"`
	Total  int64 `json:"total"`
}

// ListResult is a page of recipes together with the total match count.
type ListResult struct {
	Items  []RecipeWithRelations `json:"items"`
	Total  int64                 `json:"total"`
	Limit  uint64                `json:"limit"`
	Offset uint64                `json:"offset"`
}
