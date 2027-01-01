package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/google/uuid"
)

// --- inputs / outputs --------------------------------------------------------

type recipeIDInput struct {
	ID string `json:"id" jsonschema:"The recipe id (UUID)"`
}

type recipeCopyInput struct {
	ID      string `json:"id" jsonschema:"The recipe id (UUID)"`
	Private bool   `json:"private,omitempty" jsonschema:"Share the copy with nobody"`
}

type recipeOutput struct {
	Recipe recipeDTO `json:"recipe"`
}

// recipeFilterInput holds the filters shared by recipe_list and recipe_suggest.
type recipeFilterInput struct {
	Source       string   `json:"source,omitempty" jsonschema:"Whose recipes: mine, family, shared (by another user) or all. Default: mine in recipe_list (all with favorites), all in recipe_suggest. Not with collectionId"`
	Statuses     []string `json:"statuses,omitempty" jsonschema:"Filter by status: draft, published, archived"`
	Difficulties []string `json:"difficulties,omitempty" jsonschema:"Filter by difficulty: easy, medium, hard"`
	PriceLevels  []string `json:"priceLevels,omitempty" jsonschema:"Filter by price level: low, medium, high"`
	Courses      []string `json:"courses,omitempty" jsonschema:"Match recipes whose course is ANY of: aperitif, starter, main, dessert, side, drink, breakfast, snack"`
	Diets        []string `json:"diets,omitempty" jsonschema:"Match recipes carrying ALL of these diets: vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free"`
	NutriScores  []string `json:"nutriScores,omitempty" jsonschema:"Filter by nutri-score letters A-E"`
	GreenScores  []string `json:"greenScores,omitempty" jsonschema:"Filter by green-score letters A-E"`
	Cuisine      string   `json:"cuisine,omitempty" jsonschema:"Filter by cuisine name (exact, case-insensitive)"`
	Tags         []string `json:"tags,omitempty" jsonschema:"Match recipes having ANY of these tag names"`
	Utensils     []string `json:"utensils,omitempty" jsonschema:"Match recipes using ANY of these utensil names"`
	MaxPrepTime  *int     `json:"maxPrepTime,omitempty" jsonschema:"Maximum prep time in minutes"`
	MaxTotalTime *int     `json:"maxTotalTime,omitempty" jsonschema:"Maximum total time (prep+cook+rest) in minutes"`
	Query        string   `json:"query,omitempty" jsonschema:"Free-text search over title, description, note and ingredient names, ignoring accents"`
}

type recipeListInput struct {
	recipeFilterInput
	Favorites    bool   `json:"favorites,omitempty" jsonschema:"true to list only the favorites of the user"`
	CollectionID string `json:"collectionId,omitempty" jsonschema:"List the recipes of this collection (UUID, see collection_list), whoever owns it. Not with source or favorites"`
	SortBy       string `json:"sortBy,omitempty" jsonschema:"Sort field: createdAt, title, prepTimeMinutes, cookTimeMinutes, difficulty, status, course (default createdAt)"`
	SortDir      string `json:"sortDir,omitempty" jsonschema:"Sort direction: asc or desc (default desc)"`
	Limit        uint64 `json:"limit,omitempty" jsonschema:"Page size, default 25, max 200"`
	Offset       uint64 `json:"offset,omitempty" jsonschema:"Number of items to skip for pagination"`
}

type recipeListOutput struct {
	Items  []recipeDTO `json:"items"`
	Total  int64       `json:"total"`
	Limit  uint64      `json:"limit"`
	Offset uint64      `json:"offset"`
}

type recipeIngredientInput struct {
	Name     string   `json:"name" jsonschema:"Ingredient name; resolved against the shared library and created if new"`
	Quantity *float64 `json:"quantity,omitempty" jsonschema:"Quantity for this recipe (e.g. 200)"`
	Unit     string   `json:"unit,omitempty" jsonschema:"Unit for the quantity (e.g. g, ml, tbsp)"`
	Note     string   `json:"note,omitempty" jsonschema:"Optional note (e.g. 'finely chopped')"`
}

type recipeUtensilInput struct {
	Name string `json:"name" jsonschema:"Utensil name; resolved against the shared library and created if new"`
	Note string `json:"note,omitempty" jsonschema:"Optional note (e.g. 'large size')"`
}

type recipeStepInput struct {
	ID              string `json:"id,omitempty" jsonschema:"recipe_patch only: id of an existing step, which keeps its images; omit it for a new step"`
	Title           string `json:"title,omitempty" jsonschema:"Optional short step title"`
	Instruction     string `json:"instruction" jsonschema:"The step instruction text"`
	DurationMinutes int    `json:"durationMinutes,omitempty" jsonschema:"Optional duration of this step in minutes"`
}

// recipeFieldsInput carries the by-name, agent-friendly recipe fields shared by
// create and (as pointers) patch.
type recipeCreateInput struct {
	Title       string `json:"title" jsonschema:"Recipe title (required)"`
	Description string `json:"description,omitempty"`
	Cuisine     string `json:"cuisine,omitempty" jsonschema:"Cuisine name; created if new"`

	Servings        int `json:"servings,omitempty" jsonschema:"Number of servings"`
	PrepTimeMinutes int `json:"prepTimeMinutes,omitempty"`
	CookTimeMinutes int `json:"cookTimeMinutes,omitempty"`
	RestTimeMinutes int `json:"restTimeMinutes,omitempty"`

	Difficulty string `json:"difficulty,omitempty" jsonschema:"easy, medium or hard (default easy)"`
	PriceLevel string `json:"priceLevel,omitempty" jsonschema:"low, medium or high (default low)"`
	Course     string `json:"course,omitempty" jsonschema:"Meal course: aperitif, starter, main, dessert, side, drink, breakfast or snack"`
	NutriScore string `json:"nutriScore,omitempty" jsonschema:"Nutri-score letter A-E"`
	GreenScore string `json:"greenScore,omitempty" jsonschema:"Green/eco-score letter A-E"`

	CaloriesKcal  *float64 `json:"caloriesKcal,omitempty" jsonschema:"Calories per serving"`
	ProteinG      *float64 `json:"proteinG,omitempty"`
	CarbsG        *float64 `json:"carbsG,omitempty"`
	FatG          *float64 `json:"fatG,omitempty"`
	SaturatedFatG *float64 `json:"saturatedFatG,omitempty"`
	SugarG        *float64 `json:"sugarG,omitempty"`
	FiberG        *float64 `json:"fiberG,omitempty"`
	SaltG         *float64 `json:"saltG,omitempty"`

	Status     string `json:"status,omitempty" jsonschema:"draft, published or archived (default published: the families it is shared with see it at once; draft keeps it private)"`
	SourceLink string `json:"sourceLink,omitempty"`
	Note       string `json:"note,omitempty"`

	Ingredients []recipeIngredientInput `json:"ingredients,omitempty" jsonschema:"Ordered ingredient lines"`
	Utensils    []recipeUtensilInput    `json:"utensils,omitempty" jsonschema:"Ordered utensil lines; names created in the shared library if new"`
	Steps       []recipeStepInput       `json:"steps,omitempty" jsonschema:"Ordered preparation steps"`
	Tags        []string                `json:"tags,omitempty" jsonschema:"Tag names; created if new"`
	Diets       []string                `json:"diets,omitempty" jsonschema:"Controlled dietary labels: vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free"`
}

type recipePatchInput struct {
	ID          string  `json:"id" jsonschema:"The recipe id (UUID) to update"`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Cuisine     *string `json:"cuisine,omitempty" jsonschema:"Set cuisine by name (created if new); empty string clears it"`

	Servings        *int `json:"servings,omitempty"`
	PrepTimeMinutes *int `json:"prepTimeMinutes,omitempty"`
	CookTimeMinutes *int `json:"cookTimeMinutes,omitempty"`
	RestTimeMinutes *int `json:"restTimeMinutes,omitempty"`

	Difficulty *string `json:"difficulty,omitempty"`
	PriceLevel *string `json:"priceLevel,omitempty"`
	Course     *string `json:"course,omitempty" jsonschema:"Meal course: aperitif, starter, main, dessert, side, drink, breakfast, snack; empty string clears it"`
	NutriScore *string `json:"nutriScore,omitempty"`
	GreenScore *string `json:"greenScore,omitempty"`

	CaloriesKcal  utils.Optional[*float64] `json:"caloriesKcal,omitzero" jsonschema:"Per serving; null clears it"`
	ProteinG      utils.Optional[*float64] `json:"proteinG,omitzero" jsonschema:"Per serving; null clears it"`
	CarbsG        utils.Optional[*float64] `json:"carbsG,omitzero" jsonschema:"Per serving; null clears it"`
	FatG          utils.Optional[*float64] `json:"fatG,omitzero" jsonschema:"Per serving; null clears it"`
	SaturatedFatG utils.Optional[*float64] `json:"saturatedFatG,omitzero" jsonschema:"Per serving; null clears it"`
	SugarG        utils.Optional[*float64] `json:"sugarG,omitzero" jsonschema:"Per serving; null clears it"`
	FiberG        utils.Optional[*float64] `json:"fiberG,omitzero" jsonschema:"Per serving; null clears it"`
	SaltG         utils.Optional[*float64] `json:"saltG,omitzero" jsonschema:"Per serving; null clears it"`

	Status     *string `json:"status,omitempty"`
	SourceLink *string `json:"sourceLink,omitempty"`
	Note       *string `json:"note,omitempty"`

	Ingredients *[]recipeIngredientInput `json:"ingredients,omitempty" jsonschema:"Replace the whole ingredient list"`
	Utensils    *[]recipeUtensilInput    `json:"utensils,omitempty" jsonschema:"Replace the whole utensil list"`
	Steps       *[]recipeStepInput       `json:"steps,omitempty" jsonschema:"Replace the whole step list. Send the id of every step to keep: a step left out is deleted"`
	Tags        *[]string                `json:"tags,omitempty" jsonschema:"Replace the whole tag set"`
	Diets       *[]string                `json:"diets,omitempty" jsonschema:"Replace the whole diet set: vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free"`
}

type recipeFavoriteInput struct {
	ID       string `json:"id" jsonschema:"The recipe id (UUID)"`
	Favorite bool   `json:"favorite" jsonschema:"true to add it to the favorites, false to remove it"`
}

type deleteOutput struct {
	Deleted bool `json:"deleted"`
}

type vocabularyOutput struct {
	Statuses       []string `json:"statuses"`
	Difficulties   []string `json:"difficulties"`
	PriceLevels    []string `json:"priceLevels"`
	Courses        []string `json:"courses"`
	Diets          []string `json:"diets"`
	Units          []string `json:"units"`
	Scores         []string `json:"scores"`
	ReferenceKinds []string `json:"referenceKinds"`
	ImageRoles     []string `json:"imageRoles"`
	SortFields     []string `json:"sortFields"`
	Notes          string   `json:"notes"`
}

// errRecipeNotOwned refuses a change to a recipe that is not the user's, readable or not.
var errRecipeNotOwned = errors.New("recipe not found among the user's own recipes, the only ones that can be changed here")

// --- handlers ----------------------------------------------------------------

func toolRecipeList(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeListInput) (*mcpsdk.CallToolResult, recipeListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeListOutput{}, errUnauthenticated
	}

	collectionID, err := parseOptID("collectionId", in.CollectionID)
	if err != nil {
		return nil, recipeListOutput{}, err
	}
	if collectionID != nil && (in.Source != "" || in.Favorites) {
		return nil, recipeListOutput{}, errors.New("collectionId cannot be combined with source or favorites")
	}
	if in.Source == "" && (in.Favorites || collectionID != nil) {
		in.Source = "all"
	}
	filter, matchable, err := in.toFilter(user.ID)
	if err != nil {
		return nil, recipeListOutput{}, err
	}
	filter.SortBy, filter.SortDir, filter.Limit, filter.Offset = in.SortBy, in.SortDir, in.Limit, in.Offset
	filter.Normalize()
	if !matchable {
		return nil, recipeListOutput{Items: []recipeDTO{}, Total: 0, Limit: filter.Limit, Offset: filter.Offset}, nil
	}

	var items []recipes.RecipeWithRelations
	var total int64
	switch {
	case collectionID != nil:
		items, total, err = recipes.R().ListCollectionRecipes(user.ID, *collectionID, filter)
	case in.Favorites:
		items, total, err = recipes.R().ListFavoriteRecipes(user.ID, filter)
	case in.onlyMine():
		items, total, err = recipes.R().List(user.ID, filter)
	default:
		items, total, err = recipes.R().ListAccessibleRecipes(user.ID, filter, nil)
	}
	if err != nil {
		return nil, recipeListOutput{}, toolErr(err, "recipe_list")
	}
	dtos := make([]recipeDTO, 0, len(items))
	for _, rec := range items {
		dtos = append(dtos, toRecipeDTO(rec, user.ID))
	}
	return nil, recipeListOutput{Items: dtos, Total: total, Limit: filter.Limit, Offset: filter.Offset}, nil
}

func toolRecipeGet(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeIDInput) (*mcpsdk.CallToolResult, recipeOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, recipeOutput{}, fmt.Errorf("invalid id %q", in.ID)
	}
	return getRecipeOutput(user.ID, id)
}

func toolRecipeFavoriteSet(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeFavoriteInput) (*mcpsdk.CallToolResult, recipeOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, recipeOutput{}, err
	}
	set := recipes.R().RemoveFavorite
	if in.Favorite {
		set = recipes.R().AddFavorite
	}
	if err := set(user.ID, id); errors.Is(err, recipes.ErrNotFound) {
		return nil, recipeOutput{}, errors.New("recipe not found")
	} else if err != nil {
		return nil, recipeOutput{}, toolErr(err, "recipe_favorite_set")
	}
	return getRecipeOutput(user.ID, id)
}

func toolRecipeCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeCreateInput) (*mcpsdk.CallToolResult, recipeOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeOutput{}, errUnauthenticated
	}

	input := recipes.RecipeInput{
		Title:           in.Title,
		Description:     in.Description,
		Cuisine:         in.Cuisine,
		Servings:        in.Servings,
		PrepTimeMinutes: in.PrepTimeMinutes,
		CookTimeMinutes: in.CookTimeMinutes,
		RestTimeMinutes: in.RestTimeMinutes,
		Difficulty:      in.Difficulty,
		PriceLevel:      in.PriceLevel,
		Course:          in.Course,
		NutriScore:      in.NutriScore,
		GreenScore:      in.GreenScore,
		Status:          in.Status,
		SourceLink:      in.SourceLink,
		Note:            in.Note,
		Ingredients:     toIngredientInputs(in.Ingredients),
		Utensils:        toUtensilInputs(in.Utensils),
		Steps:           toStepInputs(in.Steps),
		Tags:            in.Tags,
		Diets:           in.Diets,
	}
	input.Nutrition = recipes.Nutrition{
		CaloriesKcal: in.CaloriesKcal, ProteinG: in.ProteinG, CarbsG: in.CarbsG, FatG: in.FatG,
		SaturatedFatG: in.SaturatedFatG, SugarG: in.SugarG, FiberG: in.FiberG, SaltG: in.SaltG,
	}

	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, recipeOutput{}, err
	}

	id, err := recipes.R().Create(user.ID, input)
	if err != nil {
		return nil, recipeOutput{}, toolErr(err, "recipe_create")
	}
	return getRecipeOutput(user.ID, id)
}

func toolRecipeCopy(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeCopyInput) (*mcpsdk.CallToolResult, recipeOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, recipeOutput{}, err
	}
	copyID, err := imagesvc.CopyRecipe(user.ID, id, in.Private)
	if errors.Is(err, recipes.ErrNotFound) {
		return nil, recipeOutput{}, errors.New("recipe not found")
	}
	if err != nil {
		return nil, recipeOutput{}, toolErr(err, "recipe_copy")
	}
	return getRecipeOutput(user.ID, copyID)
}

func toolRecipePatch(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipePatchInput) (*mcpsdk.CallToolResult, recipeOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, recipeOutput{}, fmt.Errorf("invalid id %q", in.ID)
	}

	var patch recipes.RecipePatch
	patchOptString(in.Title, &patch.Title)
	patchOptString(in.Description, &patch.Description)
	patchOptString(in.Cuisine, &patch.Cuisine)
	patchOptInt(in.Servings, &patch.Servings)
	patchOptInt(in.PrepTimeMinutes, &patch.PrepTimeMinutes)
	patchOptInt(in.CookTimeMinutes, &patch.CookTimeMinutes)
	patchOptInt(in.RestTimeMinutes, &patch.RestTimeMinutes)
	patchOptString(in.Difficulty, &patch.Difficulty)
	patchOptString(in.PriceLevel, &patch.PriceLevel)
	patchOptString(in.Course, &patch.Course)
	patchOptString(in.NutriScore, &patch.NutriScore)
	patchOptString(in.GreenScore, &patch.GreenScore)
	patch.CaloriesKcal = in.CaloriesKcal
	patch.ProteinG = in.ProteinG
	patch.CarbsG = in.CarbsG
	patch.FatG = in.FatG
	patch.SaturatedFatG = in.SaturatedFatG
	patch.SugarG = in.SugarG
	patch.FiberG = in.FiberG
	patch.SaltG = in.SaltG
	patchOptString(in.Status, &patch.Status)
	patchOptString(in.SourceLink, &patch.SourceLink)
	patchOptString(in.Note, &patch.Note)

	if in.Ingredients != nil {
		patch.Ingredients = utils.Optional[[]recipes.IngredientInput]{Present: true, Value: toIngredientInputs(*in.Ingredients)}
	}
	if in.Utensils != nil {
		patch.Utensils = utils.Optional[[]recipes.UtensilInput]{Present: true, Value: toUtensilInputs(*in.Utensils)}
	}
	if in.Steps != nil {
		steps, err := toStepPatch(user.ID, id, *in.Steps)
		if err != nil {
			return nil, recipeOutput{}, err
		}
		patch.Steps = utils.Optional[[]recipes.StepInput]{Present: true, Value: steps}
	}
	if in.Tags != nil {
		patch.Tags = utils.Optional[[]string]{Present: true, Value: *in.Tags}
	}
	if in.Diets != nil {
		patch.Diets = utils.Optional[[]string]{Present: true, Value: *in.Diets}
	}

	if ok, err := patch.IsValid(); !ok {
		return nil, recipeOutput{}, err
	}
	if err := recipes.R().Patch(user.ID, id, patch); err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			return nil, recipeOutput{}, errRecipeNotOwned
		}
		return nil, recipeOutput{}, toolErr(err, "recipe_patch")
	}
	return getRecipeOutput(user.ID, id)
}

func toolRecipeDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, deleteOutput{}, fmt.Errorf("invalid id %q", in.ID)
	}
	err = recipes.R().Delete(user.ID, id)
	if err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			return nil, deleteOutput{}, errRecipeNotOwned
		}
		return nil, deleteOutput{}, toolErr(err, "recipe_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}

func toolRecipeVocabulary(_ context.Context, _ *mcpsdk.CallToolRequest, _ struct{}) (*mcpsdk.CallToolResult, vocabularyOutput, error) {
	v := recipes.BuildVocabulary()
	return nil, vocabularyOutput{
		Statuses:       v.Statuses,
		Difficulties:   v.Difficulties,
		PriceLevels:    v.PriceLevels,
		Courses:        v.Courses,
		Diets:          v.Diets,
		Units:          v.Units,
		Scores:         v.Scores,
		ReferenceKinds: v.ReferenceKinds,
		ImageRoles:     v.ImageRoles,
		SortFields:     v.SortFields,
		Notes:          "Times are in minutes; nutritional values are per serving. Ingredients and utensils come from a shared library and are addressed by name (auto-created). Cuisine/tag are per-user references, also by name. Course is a single meal-role enum; diets are a fixed controlled vocabulary (diet filters are ANDed). Units are locale-independent code suggestions for an ingredient's unit; the field is free-form (any string, including empty, is accepted).",
	}, nil
}

// --- helpers -----------------------------------------------------------------

func getRecipeOutput(userID, id uuid.UUID) (*mcpsdk.CallToolResult, recipeOutput, error) {
	rec, _, found, err := recipes.R().GetSharedRecipe(userID, id)
	if err != nil {
		return nil, recipeOutput{}, toolErr(err, "recipe_get")
	}
	if !found {
		return nil, recipeOutput{}, errors.New("recipe not found")
	}
	return nil, recipeOutput{Recipe: toRecipeDTO(rec, userID)}, nil
}

func toIngredientInputs(in []recipeIngredientInput) []recipes.IngredientInput {
	out := make([]recipes.IngredientInput, 0, len(in))
	for _, i := range in {
		out = append(out, recipes.IngredientInput{Name: i.Name, Quantity: i.Quantity, Unit: i.Unit, Note: i.Note})
	}
	return out
}

func toUtensilInputs(in []recipeUtensilInput) []recipes.UtensilInput {
	out := make([]recipes.UtensilInput, 0, len(in))
	for _, u := range in {
		out = append(out, recipes.UtensilInput{Name: u.Name, Note: u.Note})
	}
	return out
}

func toStepInputs(in []recipeStepInput) []recipes.StepInput {
	out := make([]recipes.StepInput, 0, len(in))
	for _, s := range in {
		out = append(out, recipes.StepInput{Title: s.Title, Instruction: s.Instruction, DurationMinutes: s.DurationMinutes})
	}
	return out
}

// toStepPatch is toStepInputs for an existing recipe, whose steps are matched by id. It refuses
// what the repository would do silently: skip a step with an unknown id, and delete the images
// of a step sent back without its id.
func toStepPatch(userID, recipeID uuid.UUID, in []recipeStepInput) ([]recipes.StepInput, error) {
	rec, found, err := recipes.R().Get(userID, recipeID)
	if err != nil {
		return nil, toolErr(err, "recipe_patch")
	}
	if !found {
		return nil, errRecipeNotOwned
	}
	existing := make(map[uuid.UUID]bool, len(rec.Steps))
	for _, s := range rec.Steps {
		existing[s.ID] = true
	}

	out := toStepInputs(in)
	kept := make(map[uuid.UUID]bool, len(in))
	for i, s := range in {
		if s.ID == "" {
			continue
		}
		id, err := uuid.Parse(s.ID)
		if err != nil || !existing[id] || kept[id] {
			return nil, fmt.Errorf("step id %q is repeated or is not a step of this recipe", s.ID)
		}
		out[i].ID, kept[id] = &id, true
	}
	for _, img := range rec.Images {
		if img.StepID != nil && !kept[*img.StepID] {
			return nil, fmt.Errorf("step %s has images that would be lost: send its id to keep it, or delete its images first", img.StepID)
		}
	}
	return out, nil
}

func (in recipeFilterInput) onlyMine() bool { return in.Source == "" || in.Source == "mine" }

// toFilter converts the tool input into a repository ListFilter. The bool result
// is false when a name-based reference filter matches nothing that exists, in which
// case the caller should short-circuit to an empty result.
func (in recipeFilterInput) toFilter(userID uuid.UUID) (recipes.ListFilter, bool, error) {
	f := recipes.ListFilter{
		Statuses:     in.Statuses,
		Difficulties: in.Difficulties,
		PriceLevels:  in.PriceLevels,
		Courses:      in.Courses,
		Diets:        in.Diets,
		NutriScores:  in.NutriScores,
		GreenScores:  in.GreenScores,
		MaxPrepTime:  in.MaxPrepTime,
		MaxTotalTime: in.MaxTotalTime,
		Search:       in.Query,
	}

	source := in.Source
	if source == "all" {
		source = ""
	}
	var err error
	if f.Sources, err = parseSource(source); err != nil {
		return f, false, err
	}

	// The names of a relative's cuisines and tags only exist in the family's references.
	listRefs := recipes.R().ListReferences
	if !in.onlyMine() {
		listRefs = recipes.R().ListAccessibleReferences
	}
	if in.Cuisine != "" {
		id, found, err := resolveExistingRef(listRefs, userID, recipes.KindCuisine, in.Cuisine)
		if err != nil {
			return f, false, err
		}
		if !found {
			return f, false, nil
		}
		idCopy := id
		f.CuisineID = &idCopy
	}
	if len(in.Tags) > 0 {
		ids, err := resolveExistingRefs(listRefs, userID, recipes.KindTag, in.Tags)
		if err != nil {
			return f, false, err
		}
		if len(ids) == 0 {
			return f, false, nil
		}
		f.TagIDs = ids
	}
	if len(in.Utensils) > 0 {
		ids, err := resolveExistingUtensils(in.Utensils)
		if err != nil {
			return f, false, err
		}
		if len(ids) == 0 {
			return f, false, nil
		}
		f.UtensilIDs = ids
	}

	return f, true, nil
}

// refLister lists the references of a kind that a user can filter on.
type refLister func(userID uuid.UUID, kind string) ([]recipes.Reference, error)

// resolveExistingRef finds an existing reference id by name (case-insensitive)
// WITHOUT creating it — used for filters, where a missing name means "no match".
func resolveExistingRef(listRefs refLister, userID uuid.UUID, kind, name string) (uuid.UUID, bool, error) {
	refs, err := listRefs(userID, kind)
	if err != nil {
		return uuid.Nil, false, toolErr(err, "reference_list")
	}
	for _, ref := range refs {
		if strings.EqualFold(ref.Name, name) {
			return ref.ID, true, nil
		}
	}
	return uuid.Nil, false, nil
}

// resolveExistingRefs maps a set of names to the ids that actually exist,
// skipping unknown names.
func resolveExistingRefs(listRefs refLister, userID uuid.UUID, kind string, names []string) ([]uuid.UUID, error) {
	refs, err := listRefs(userID, kind)
	if err != nil {
		return nil, toolErr(err, "reference_list")
	}
	byName := make(map[string]uuid.UUID, len(refs))
	for _, ref := range refs {
		byName[strings.ToLower(ref.Name)] = ref.ID
	}
	ids := make([]uuid.UUID, 0, len(names))
	for _, n := range names {
		if id, ok := byName[strings.ToLower(strings.TrimSpace(n))]; ok {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// resolveExistingUtensils maps utensil names to existing shared-library ids.
func resolveExistingUtensils(names []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(names))
	for _, n := range names {
		items, err := recipes.R().ListUtensils(strings.TrimSpace(n), 0)
		if err != nil {
			return nil, toolErr(err, "utensil_list")
		}
		for _, u := range items {
			if strings.EqualFold(u.Name, strings.TrimSpace(n)) {
				ids = append(ids, u.ID)
				break
			}
		}
	}
	return ids, nil
}

func patchOptString(src *string, dst *utils.Optional[string]) {
	if src != nil {
		*dst = utils.Optional[string]{Present: true, Value: *src}
	}
}

func patchOptInt(src *int, dst *utils.Optional[int]) {
	if src != nil {
		*dst = utils.Optional[int]{Present: true, Value: *src}
	}
}
