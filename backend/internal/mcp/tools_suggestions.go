package mcp

import (
	"context"
	"fmt"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/suggestions"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// defaultSuggestions is lower than the page of recipe_list: the agent picks from a short list.
const defaultSuggestions = 10

type recipeSuggestInput struct {
	recipeFilterInput
	Count          int      `json:"count,omitempty" jsonschema:"Number of suggestions, default 10, max 200"`
	MealPlanID     string   `json:"mealPlanId,omitempty" jsonschema:"Suggest for this meal plan (UUID): its recipes are left out, and the suggestions differ from them"`
	ShoppingListID string   `json:"shoppingListId,omitempty" jsonschema:"Suggest for this shopping list (UUID), in the same way"`
	ExcludeIDs     []string `json:"excludeIds,omitempty" jsonschema:"Recipe ids (UUIDs) to leave out, e.g. those already suggested"`
}

type recipeSuggestionDTO struct {
	Recipe       recipeDTO `json:"recipe"`
	Reason       string    `json:"reason" jsonschema:"never_cooked, long_ago or recent"`
	LastCookedAt string    `json:"lastCookedAt,omitempty"`
}

type recipeSuggestOutput struct {
	Suggestions []recipeSuggestionDTO `json:"suggestions"`
}

func toolRecipeSuggest(ctx context.Context, _ *mcpsdk.CallToolRequest, in recipeSuggestInput) (*mcpsdk.CallToolResult, recipeSuggestOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, recipeSuggestOutput{}, errUnauthenticated
	}
	if in.Count < 0 || in.Count > recipes.MaxLimit {
		return nil, recipeSuggestOutput{}, fmt.Errorf("count must be between 1 and %d", recipes.MaxLimit)
	}
	if in.Count == 0 {
		in.Count = defaultSuggestions
	}
	if in.Source == "" {
		in.Source = "all"
	}
	filter, matchable, err := in.toFilter(user.ID)
	if err != nil {
		return nil, recipeSuggestOutput{}, err
	}
	exclude := make([]uuid.UUID, 0, len(in.ExcludeIDs))
	for _, raw := range in.ExcludeIDs {
		id, err := parseID("excludeIds entry", raw)
		if err != nil {
			return nil, recipeSuggestOutput{}, err
		}
		exclude = append(exclude, id)
	}
	// Context ignores what the user cannot see: the agent is told instead.
	mealPlanID, err := parseOptID("mealPlanId", in.MealPlanID)
	if err != nil {
		return nil, recipeSuggestOutput{}, err
	}
	if mealPlanID != nil {
		if _, _, err := getMealPlanOutput(user.ID, *mealPlanID); err != nil {
			return nil, recipeSuggestOutput{}, err
		}
	}
	shoppingListID, err := parseOptID("shoppingListId", in.ShoppingListID)
	if err != nil {
		return nil, recipeSuggestOutput{}, err
	}
	if shoppingListID != nil {
		if _, _, err := getShoppingListOutput(user.ID, *shoppingListID); err != nil {
			return nil, recipeSuggestOutput{}, err
		}
	}
	out := recipeSuggestOutput{Suggestions: []recipeSuggestionDTO{}}
	if !matchable {
		return nil, out, nil
	}

	contextIDs, contextRecs, err := suggestions.Context(user.ID, mealPlanID, shoppingListID)
	if err != nil {
		return nil, recipeSuggestOutput{}, toolErr(err, "recipe_suggest")
	}
	ranked, err := suggestions.Rank(user.ID, filter, append(exclude, contextIDs...), contextRecs, in.Count)
	if err != nil {
		return nil, recipeSuggestOutput{}, toolErr(err, "recipe_suggest")
	}
	for _, s := range ranked {
		dto := recipeSuggestionDTO{Recipe: toRecipeDTO(s.RecipeWithRelations, user.ID), Reason: s.Reason}
		if s.LastCookedAt != nil {
			dto.LastCookedAt = fmtTime(*s.LastCookedAt)
		}
		out.Suggestions = append(out.Suggestions, dto)
	}
	return nil, out, nil
}
