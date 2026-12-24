package mcp

import (
	"context"
	"errors"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/wishes"
	"github.com/google/uuid"
)

// --- inputs / outputs ----------------------------------------------------------

type wishListInput struct {
	Source    string `json:"source,omitempty" jsonschema:"Filter by origin: mine or family (omit for both)"`
	Fulfilled *bool  `json:"fulfilled,omitempty" jsonschema:"Completion filter: omit for all wishes, false for active (not-yet-done), true for done"`
	Limit     uint64 `json:"limit,omitempty" jsonschema:"Page size (default 50)"`
	Offset    uint64 `json:"offset,omitempty" jsonschema:"Page offset"`
}

type wishListOutput struct {
	Wishes []wishes.Wish `json:"wishes"`
	Total  int64         `json:"total"`
}

type wishCreateInput struct {
	RecipeID  string   `json:"recipeId,omitempty" jsonschema:"A recipe id (UUID) accessible to you; omit for a free-text wish"`
	Label     string   `json:"label,omitempty" jsonschema:"Free-text wish (e.g. 'craving sushi'); required when recipeId is omitted"`
	Note      string   `json:"note,omitempty" jsonschema:"Optional annotation"`
	Private   bool     `json:"private,omitempty" jsonschema:"When true, keep this wish visible to you only (not any of your families)"`
	FamilyIDs []string `json:"familyIds,omitempty" jsonschema:"Family group ids (UUIDs) to share this wish with; omit to share with your default families, ignored when private is true"`
}

type wishUpdateInput struct {
	ID        string   `json:"id" jsonschema:"The wish id (UUID) to update"`
	RecipeID  string   `json:"recipeId,omitempty" jsonschema:"A recipe id (UUID) accessible to the author; omit for a free-text wish"`
	Label     string   `json:"label,omitempty" jsonschema:"Free-text wish; required when recipeId is omitted"`
	Note      string   `json:"note,omitempty" jsonschema:"Optional annotation"`
	Private   bool     `json:"private,omitempty" jsonschema:"When true, keep this wish visible to the author only"`
	FamilyIDs []string `json:"familyIds,omitempty" jsonschema:"Family group ids (UUIDs) to share this wish with; omit to leave the current sharing unchanged, ignored when private is true"`
}

type wishIDInput struct {
	ID string `json:"id" jsonschema:"The wish id (UUID)"`
}

type wishFulfillInput struct {
	ID        string `json:"id" jsonschema:"The wish id (UUID)"`
	Fulfilled bool   `json:"fulfilled" jsonschema:"true to mark done, false to reactivate"`
}

type wishToMealPlanInput struct {
	ID         string `json:"id" jsonschema:"The wish id (UUID)"`
	MealPlanID string `json:"mealPlanId" jsonschema:"The target meal plan id (UUID) you can edit"`
	Fulfill    bool   `json:"fulfill,omitempty" jsonschema:"Also mark the wish done (kept as history, not deleted)"`
}

type wishToShoppingListInput struct {
	ID             string `json:"id" jsonschema:"The wish id (UUID)"`
	ShoppingListID string `json:"shoppingListId" jsonschema:"The target shopping list id (UUID) you can edit"`
	Servings       *int   `json:"servings,omitempty" jsonschema:"Number of persons to scale the quantities to; omit to use the servings of the recipe"`
	Fulfill        bool   `json:"fulfill,omitempty" jsonschema:"Also mark the wish done (kept as history, not deleted)"`
}

type wishOutput struct {
	Wish wishes.Wish `json:"wish"`
}

type wishToMealPlanOutput struct {
	Fulfilled bool                    `json:"fulfilled"`
	MealPlan  planning.MealPlanDetail `json:"mealPlan"`
}

// --- handlers ------------------------------------------------------------------

func toolWishList(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	filter := wishes.WishFilter{Fulfilled: in.Fulfilled, Limit: in.Limit, Offset: in.Offset}
	if in.Source != "" {
		filter.Sources = []string{in.Source}
	}
	list, total, err := wishes.R().ListWishes(user.ID, filter)
	if err != nil {
		return nil, wishListOutput{}, toolErr(err, "wish_list")
	}
	return nil, wishListOutput{Wishes: list, Total: total}, nil
}

func toolWishCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishCreateInput) (*mcpsdk.CallToolResult, wishOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishOutput{}, errUnauthenticated
	}
	familyIDs, err := parseFamilyIDs(user.ID, in.Private, in.FamilyIDs)
	if err != nil {
		return nil, wishOutput{}, err
	}
	input := wishes.WishInput{Label: in.Label, Note: in.Note, FamilyIDs: familyIDs}
	if in.RecipeID != "" {
		rid, err := uuid.Parse(in.RecipeID)
		if err != nil {
			return nil, wishOutput{}, errors.New("invalid recipeId")
		}
		input.RecipeID = &rid
	}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, wishOutput{}, err
	}
	id, err := wishes.R().CreateWish(user.ID, input)
	if err != nil {
		return nil, wishOutput{}, wishToolErr(err, "wish_create")
	}
	return getWishOutput(user.ID, id)
}

func toolWishUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishUpdateInput) (*mcpsdk.CallToolResult, wishOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishOutput{}, errors.New("invalid wish id")
	}
	familyIDs, err := parseFamilyIDs(user.ID, in.Private, in.FamilyIDs)
	if err != nil {
		return nil, wishOutput{}, err
	}
	input := wishes.WishInput{Label: in.Label, Note: in.Note, FamilyIDs: familyIDs}
	if in.RecipeID != "" {
		rid, err := uuid.Parse(in.RecipeID)
		if err != nil {
			return nil, wishOutput{}, errors.New("invalid recipeId")
		}
		input.RecipeID = &rid
	}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, wishOutput{}, err
	}
	if err := wishes.R().UpdateWish(user.ID, id, input); err != nil {
		return nil, wishOutput{}, wishToolErr(err, "wish_update")
	}
	return getWishOutput(user.ID, id)
}

func toolWishDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, deleteOutput{}, errors.New("invalid wish id")
	}
	if err := wishes.R().DeleteWish(user.ID, id); err != nil {
		return nil, deleteOutput{}, wishToolErr(err, "wish_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}

func toolWishFulfill(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishFulfillInput) (*mcpsdk.CallToolResult, wishOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishOutput{}, errors.New("invalid wish id")
	}
	if err := wishes.R().SetWishFulfilled(user.ID, id, in.Fulfilled); err != nil {
		return nil, wishOutput{}, wishToolErr(err, "wish_fulfill")
	}
	return getWishOutput(user.ID, id)
}

func toolWishToMealPlan(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishToMealPlanInput) (*mcpsdk.CallToolResult, wishToMealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishToMealPlanOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishToMealPlanOutput{}, errors.New("invalid wish id")
	}
	mealPlanID, err := uuid.Parse(in.MealPlanID)
	if err != nil {
		return nil, wishToMealPlanOutput{}, errors.New("invalid mealPlanId")
	}

	wish, found, err := wishes.R().GetWish(user.ID, id)
	if err != nil {
		return nil, wishToMealPlanOutput{}, toolErr(err, "wish_to_meal_plan")
	}
	if !found {
		return nil, wishToMealPlanOutput{}, errors.New("wish not found")
	}

	entry := planning.MealPlanEntryInput{RecipeID: wish.RecipeID, Label: wish.Label}
	if _, err := planning.R().AddMealPlanEntry(user.ID, mealPlanID, entry); err != nil {
		return nil, wishToMealPlanOutput{}, mealPlanRecipeErr(err, "wish_to_meal_plan")
	}

	fulfilled := false
	if in.Fulfill {
		if err := wishes.R().SetWishFulfilled(user.ID, id, true); err != nil {
			return nil, wishToMealPlanOutput{}, wishToolErr(err, "wish_to_meal_plan")
		}
		fulfilled = true
	}

	plan, found, err := planning.R().GetMealPlan(user.ID, mealPlanID)
	if err != nil || !found {
		return nil, wishToMealPlanOutput{}, toolErr(err, "wish_to_meal_plan")
	}
	return nil, wishToMealPlanOutput{Fulfilled: fulfilled, MealPlan: plan}, nil
}

func toolWishToShoppingList(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishToShoppingListInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	_, wish, err := getWishOutput(user.ID, id)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if wish.Wish.RecipeID == nil {
		return nil, shoppingListOutput{}, errors.New("this wish is free text, without ingredients: use shopping_list_items_add")
	}
	_, list, err := toolShoppingRecipeAdd(ctx, nil, shoppingRecipeAddInput{
		ShoppingListID: in.ShoppingListID, RecipeID: wish.Wish.RecipeID.String(), Servings: in.Servings,
	})
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if in.Fulfill {
		if err := wishes.R().SetWishFulfilled(user.ID, id, true); err != nil {
			return nil, shoppingListOutput{}, wishToolErr(err, "wish_to_shopping_list")
		}
	}
	return nil, list, nil
}

// --- helpers -------------------------------------------------------------------

// getWishOutput loads a wish the user can see and wraps it for a tool result.
func getWishOutput(userID, id uuid.UUID) (*mcpsdk.CallToolResult, wishOutput, error) {
	wish, found, err := wishes.R().GetWish(userID, id)
	if err != nil {
		return nil, wishOutput{}, toolErr(err, "wish_get")
	}
	if !found {
		return nil, wishOutput{}, errors.New("wish not found")
	}
	return nil, wishOutput{Wish: wish}, nil
}

// wishToolErr maps wish mutation errors to friendly tool errors.
func wishToolErr(err error, op string) error {
	switch {
	case errors.Is(err, wishes.ErrWishNotFound):
		return errors.New("wish not found")
	case errors.Is(err, wishes.ErrWishInvalid):
		return wishes.ErrWishInvalid
	case errors.Is(err, wishes.ErrForbidden):
		return wishes.ErrForbidden
	default:
		return toolErr(err, op)
	}
}
