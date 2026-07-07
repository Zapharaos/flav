package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/google/uuid"
)

// --- inputs / outputs --------------------------------------------------------

type recipeIDInput struct {
	ID string `json:"id" jsonschema:"The recipe id (UUID)"`
}

type recipeOutput struct {
	Recipe recipeDTO `json:"recipe"`
}

type recipeListInput struct {
	Statuses     []string `json:"statuses,omitempty" jsonschema:"Filter by status: draft, published, archived"`
	Difficulties []string `json:"difficulties,omitempty" jsonschema:"Filter by difficulty: easy, medium, hard"`
	PriceLevels  []string `json:"priceLevels,omitempty" jsonschema:"Filter by price level: low, medium, high"`
	Courses      []string `json:"courses,omitempty" jsonschema:"Match recipes whose course is ANY of: aperitif, starter, main, dessert, side, drink, breakfast, snack"`
	Diets        []string `json:"diets,omitempty" jsonschema:"Match recipes carrying ALL of these diets: vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free"`
	NutriScores  []string `json:"nutriScores,omitempty" jsonschema:"Filter by nutri-score letters A-E"`
	GreenScores  []string `json:"greenScores,omitempty" jsonschema:"Filter by green-score letters A-E"`
	Cuisine      string   `json:"cuisine,omitempty" jsonschema:"Filter by cuisine name (exact, case-insensitive)"`
	Categories   []string `json:"categories,omitempty" jsonschema:"Match recipes having ANY of these category names"`
	Tags         []string `json:"tags,omitempty" jsonschema:"Match recipes having ANY of these tag names"`
	Utensils     []string `json:"utensils,omitempty" jsonschema:"Match recipes using ANY of these utensil names"`
	MaxPrepTime  *int     `json:"maxPrepTime,omitempty" jsonschema:"Maximum prep time in minutes"`
	MaxTotalTime *int     `json:"maxTotalTime,omitempty" jsonschema:"Maximum total time (prep+cook+rest) in minutes"`
	Query        string   `json:"query,omitempty" jsonschema:"Free-text search over title, description and note"`
	SortBy       string   `json:"sortBy,omitempty" jsonschema:"Sort field: createdAt, title, prepTimeMinutes, cookTimeMinutes, difficulty, status, course (default createdAt)"`
	SortDir      string   `json:"sortDir,omitempty" jsonschema:"Sort direction: asc or desc (default desc)"`
	Limit        uint64   `json:"limit,omitempty" jsonschema:"Page size, default 25, max 200"`
	Offset       uint64   `json:"offset,omitempty" jsonschema:"Number of items to skip for pagination"`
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

	Status     string `json:"status,omitempty" jsonschema:"draft, published or archived (default draft)"`
	SourceLink string `json:"sourceLink,omitempty"`
	Note       string `json:"note,omitempty"`

	Ingredients []recipeIngredientInput `json:"ingredients,omitempty" jsonschema:"Ordered ingredient lines"`
	Utensils    []recipeUtensilInput    `json:"utensils,omitempty" jsonschema:"Ordered utensil lines; names created in the shared library if new"`
	Steps       []recipeStepInput       `json:"steps,omitempty" jsonschema:"Ordered preparation steps"`
	Categories  []string                `json:"categories,omitempty" jsonschema:"Category names; created if new"`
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

	Status     *string `json:"status,omitempty"`
	SourceLink *string `json:"sourceLink,omitempty"`
	Note       *string `json:"note,omitempty"`

	Ingredients *[]recipeIngredientInput `json:"ingredients,omitempty" jsonschema:"Replace the whole ingredient list"`
	Utensils    *[]recipeUtensilInput    `json:"utensils,omitempty" jsonschema:"Replace the whole utensil list"`
	Steps       *[]recipeStepInput       `json:"steps,omitempty" jsonschema:"Replace the whole step list"`
	Categories  *[]string                `json:"categories,omitempty" jsonschema:"Replace the whole category set"`
	Tags        *[]string                `json:"tags,omitempty" jsonschema:"Replace the whole tag set"`
	Diets       *[]string                `json:"diets,omitempty" jsonschema:"Replace the whole diet set: vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free"`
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

// --- handlers ----------------------------------------------------------------

func toolRecipeList(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeListInput) (*mcpsdk.CallToolResult, recipeListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeListOutput{}, errUnauthenticated
	}

	filter, matchable, err := in.toFilter(user.ID)
	if err != nil {
		return nil, recipeListOutput{}, err
	}
	filter.Normalize()
	if !matchable {
		return nil, recipeListOutput{Items: []recipeDTO{}, Total: 0, Limit: filter.Limit, Offset: filter.Offset}, nil
	}

	items, total, err := recipes.R().List(user.ID, filter)
	if err != nil {
		return nil, recipeListOutput{}, toolErr(err, "recipe_list")
	}
	dtos := make([]recipeDTO, 0, len(items))
	for _, rec := range items {
		dtos = append(dtos, toRecipeDTO(rec))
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
		Categories:      in.Categories,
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
		patch.Steps = utils.Optional[[]recipes.StepInput]{Present: true, Value: toStepInputs(*in.Steps)}
	}
	if in.Categories != nil {
		patch.Categories = utils.Optional[[]string]{Present: true, Value: *in.Categories}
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
			return nil, recipeOutput{}, errors.New("recipe not found")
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
	if err := recipes.R().Delete(user.ID, id); err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			return nil, deleteOutput{}, errors.New("recipe not found")
		}
		return nil, deleteOutput{}, toolErr(err, "recipe_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}

func toolRecipeStats(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeListInput) (*mcpsdk.CallToolResult, recipes.Stats, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipes.Stats{}, errUnauthenticated
	}
	filter, matchable, err := in.toFilter(user.ID)
	if err != nil {
		return nil, recipes.Stats{}, err
	}
	if !matchable {
		return nil, recipes.Stats{}, nil
	}
	stats, err := recipes.R().Stats(user.ID, filter)
	if err != nil {
		return nil, recipes.Stats{}, toolErr(err, "recipe_stats")
	}
	return nil, stats, nil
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
		Notes:          "Times are in minutes; nutritional values are per serving. Ingredients and utensils come from a shared library and are addressed by name (auto-created). Cuisine/category/tag are per-user references, also by name. Course is a single meal-role enum; diets are a fixed controlled vocabulary (diet filters are ANDed). Units are locale-independent code suggestions for an ingredient's unit; the field is free-form (any string, including empty, is accepted).",
	}, nil
}

// --- helpers -----------------------------------------------------------------

func getRecipeOutput(userID, id uuid.UUID) (*mcpsdk.CallToolResult, recipeOutput, error) {
	rec, found, err := recipes.R().Get(userID, id)
	if err != nil {
		return nil, recipeOutput{}, toolErr(err, "recipe_get")
	}
	if !found {
		return nil, recipeOutput{}, errors.New("recipe not found")
	}
	return nil, recipeOutput{Recipe: toRecipeDTO(rec)}, nil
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

// toFilter converts the tool input into a repository ListFilter. The bool result
// is false when a name-based reference filter matches nothing that exists, in which
// case the caller should short-circuit to an empty result.
func (in recipeListInput) toFilter(userID uuid.UUID) (recipes.ListFilter, bool, error) {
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
		SortBy:       in.SortBy,
		SortDir:      in.SortDir,
		Limit:        in.Limit,
		Offset:       in.Offset,
	}

	if in.Cuisine != "" {
		id, found, err := resolveExistingRef(userID, recipes.KindCuisine, in.Cuisine)
		if err != nil {
			return f, false, err
		}
		if !found {
			return f, false, nil
		}
		idCopy := id
		f.CuisineID = &idCopy
	}
	if len(in.Categories) > 0 {
		ids, err := resolveExistingRefs(userID, recipes.KindCategory, in.Categories)
		if err != nil {
			return f, false, err
		}
		if len(ids) == 0 {
			return f, false, nil
		}
		f.CategoryIDs = ids
	}
	if len(in.Tags) > 0 {
		ids, err := resolveExistingRefs(userID, recipes.KindTag, in.Tags)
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

// resolveExistingRef finds an existing reference id by name (case-insensitive)
// WITHOUT creating it — used for filters, where a missing name means "no match".
func resolveExistingRef(userID uuid.UUID, kind, name string) (uuid.UUID, bool, error) {
	refs, err := recipes.R().ListReferences(userID, kind)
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
func resolveExistingRefs(userID uuid.UUID, kind string, names []string) ([]uuid.UUID, error) {
	refs, err := recipes.R().ListReferences(userID, kind)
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
