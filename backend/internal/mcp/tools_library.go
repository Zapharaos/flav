package mcp

import (
	"context"
	"errors"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// The ingredient and utensil libraries are shared by all users. Any user may list
// and add entries; editing/deleting them is reserved to admins (HTTP API only).

type librarySearchInput struct {
	Query string `json:"query,omitempty" jsonschema:"Case-insensitive name search"`
	Limit uint64 `json:"limit,omitempty" jsonschema:"Max results (default/max 200)"`
}

type nameCreateInput struct {
	Name string `json:"name" jsonschema:"Name to add to the shared library"`
}

type ingredientListOutput struct {
	Ingredients []ingredientDTO `json:"ingredients"`
}

type ingredientOutput struct {
	Ingredient ingredientDTO `json:"ingredient"`
}

type utensilListOutput struct {
	Utensils []utensilDTO `json:"utensils"`
}

type utensilOutput struct {
	Utensil utensilDTO `json:"utensil"`
}

func toolIngredientList(ctx context.Context, _ *mcpsdk.CallToolRequest, in librarySearchInput) (*mcpsdk.CallToolResult, ingredientListOutput, error) {
	if _, ok := userFromCtx(ctx); !ok {
		return nil, ingredientListOutput{}, errUnauthenticated
	}
	items, err := recipes.R().ListIngredients(in.Query, in.Limit)
	if err != nil {
		return nil, ingredientListOutput{}, toolErr(err, "ingredient_list")
	}
	return nil, ingredientListOutput{Ingredients: toIngredientDTOs(items)}, nil
}

func toolIngredientCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in nameCreateInput) (*mcpsdk.CallToolResult, ingredientOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, ingredientOutput{}, errUnauthenticated
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ingredientOutput{}, recipes.ErrIngredientNameRequired
	}
	id, err := recipes.R().ResolveIngredient(user.ID, name)
	if err != nil {
		return nil, ingredientOutput{}, toolErr(err, "ingredient_create")
	}
	ing, found, err := recipes.R().GetIngredient(id)
	if err != nil {
		return nil, ingredientOutput{}, toolErr(err, "ingredient_get")
	}
	if !found {
		return nil, ingredientOutput{}, errors.New("ingredient not found")
	}
	return nil, ingredientOutput{Ingredient: ingredientDTO{ID: ing.ID.String(), Name: ing.Name}}, nil
}

func toolUtensilList(ctx context.Context, _ *mcpsdk.CallToolRequest, in librarySearchInput) (*mcpsdk.CallToolResult, utensilListOutput, error) {
	if _, ok := userFromCtx(ctx); !ok {
		return nil, utensilListOutput{}, errUnauthenticated
	}
	items, err := recipes.R().ListUtensils(in.Query, in.Limit)
	if err != nil {
		return nil, utensilListOutput{}, toolErr(err, "utensil_list")
	}
	return nil, utensilListOutput{Utensils: toUtensilDTOs(items)}, nil
}

func toolUtensilCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in nameCreateInput) (*mcpsdk.CallToolResult, utensilOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, utensilOutput{}, errUnauthenticated
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, utensilOutput{}, recipes.ErrUtensilNameRequired
	}
	id, err := recipes.R().ResolveUtensil(user.ID, name)
	if err != nil {
		return nil, utensilOutput{}, toolErr(err, "utensil_create")
	}
	ut, found, err := recipes.R().GetUtensil(id)
	if err != nil {
		return nil, utensilOutput{}, toolErr(err, "utensil_get")
	}
	if !found {
		return nil, utensilOutput{}, errors.New("utensil not found")
	}
	return nil, utensilOutput{Utensil: utensilDTO{ID: ut.ID.String(), Name: ut.Name}}, nil
}
