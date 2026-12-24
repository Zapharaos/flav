package mcp

import (
	"context"
	"errors"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/shopping"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// --- inputs / outputs ----------------------------------------------------------

type shoppingListIDInput struct {
	ID string `json:"id" jsonschema:"The shopping list id (UUID)"`
}

type shoppingListCreateInput struct {
	Name        string   `json:"name,omitempty" jsonschema:"Name, unique among the user's active shopping lists; required unless mealPlanId is given (defaults to the name of the plan)"`
	Description string   `json:"description,omitempty"`
	MealPlanID  string   `json:"mealPlanId,omitempty" jsonschema:"Fill the list with the ingredients of this meal plan (UUID)"`
	Private     bool     `json:"private,omitempty" jsonschema:"When true, keep it visible to the user only (not any of their families)"`
	FamilyIDs   []string `json:"familyIds,omitempty" jsonschema:"Family ids (UUIDs, see family_list) to share it with; omit to share with the user's default families, ignored when private is true"`
}

type shoppingListUpdateInput struct {
	ID          string  `json:"id" jsonschema:"The shopping list id (UUID)"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Archived    *bool   `json:"archived,omitempty" jsonschema:"true to archive, false to restore"`
}

type shoppingItemInput struct {
	Name     string   `json:"name" jsonschema:"What to buy"`
	Quantity *float64 `json:"quantity,omitempty"`
	Unit     string   `json:"unit,omitempty" jsonschema:"Unit for the quantity (e.g. g, ml, piece)"`
}

type shoppingItemsAddInput struct {
	ShoppingListID string              `json:"shoppingListId" jsonschema:"The shopping list id (UUID)"`
	Items          []shoppingItemInput `json:"items" jsonschema:"The items to add, at least one"`
}

type shoppingItemUpdateInput struct {
	ShoppingListID string   `json:"shoppingListId" jsonschema:"The shopping list id (UUID)"`
	ItemID         string   `json:"itemId" jsonschema:"The item id (UUID)"`
	Name           *string  `json:"name,omitempty"`
	Quantity       *float64 `json:"quantity,omitempty"`
	Unit           *string  `json:"unit,omitempty"`
	Checked        *bool    `json:"checked,omitempty" jsonschema:"true once bought"`
}

type shoppingItemIDInput struct {
	ShoppingListID string `json:"shoppingListId" jsonschema:"The shopping list id (UUID)"`
	ItemID         string `json:"itemId" jsonschema:"The item id (UUID)"`
}

type shoppingRecipeAddInput struct {
	ShoppingListID string `json:"shoppingListId" jsonschema:"The shopping list id (UUID)"`
	RecipeID       string `json:"recipeId" jsonschema:"A recipe id (UUID) the user can access"`
	Servings       *int   `json:"servings,omitempty" jsonschema:"Number of persons to scale the quantities to; omit to use the servings of the recipe"`
}

type shoppingRecipeIDInput struct {
	ShoppingListID string `json:"shoppingListId" jsonschema:"The shopping list id (UUID)"`
	RecipeID       string `json:"recipeId" jsonschema:"The recipe id (UUID), see sourceRecipeId in the items"`
}

type shoppingMealPlanAddInput struct {
	ShoppingListID string `json:"shoppingListId" jsonschema:"The shopping list id (UUID)"`
	MealPlanID     string `json:"mealPlanId" jsonschema:"The meal plan id (UUID)"`
}

type shoppingListListOutput struct {
	ShoppingLists []planning.ShoppingList `json:"shoppingLists"`
}

// shoppingListOutput leaves out the views by recipe and by ingredient of the HTTP API, which
// repeat every item twice.
type shoppingListOutput struct {
	ShoppingList planning.ShoppingList       `json:"shoppingList"`
	Items        []planning.ShoppingListItem `json:"items"`
}

// --- handlers ------------------------------------------------------------------

func toolShoppingListList(ctx context.Context, _ *mcpsdk.CallToolRequest, in planningListInput) (*mcpsdk.CallToolResult, shoppingListListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListListOutput{}, errUnauthenticated
	}
	sources, err := parseSource(in.Source)
	if err != nil {
		return nil, shoppingListListOutput{}, err
	}
	lists, err := planning.R().ListShoppingLists(user.ID, planning.ShoppingListListFilter{Archived: in.Archived, Sources: sources})
	if err != nil {
		return nil, shoppingListListOutput{}, toolErr(err, "shopping_list_list")
	}
	return nil, shoppingListListOutput{ShoppingLists: lists}, nil
}

func toolShoppingListGet(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingListIDInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	return getShoppingListOutput(user.ID, id)
}

func toolShoppingListCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingListCreateInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	familyIDs, err := parseFamilyIDs(user.ID, in.Private, in.FamilyIDs)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	input := planning.ShoppingListInput{Name: in.Name, Description: in.Description, FamilyIDs: familyIDs}
	input.Normalize()

	var items []planning.ShoppingListItemInput
	if in.MealPlanID != "" {
		var planName string
		if planName, items, err = mealPlanItems(user.ID, in.MealPlanID); err != nil {
			return nil, shoppingListOutput{}, err
		}
		if input.Name == "" {
			input.Name = planName
		}
	}
	if ok, err := input.IsValid(); !ok {
		return nil, shoppingListOutput{}, err
	}
	id, err := planning.R().CreateShoppingList(user.ID, input)
	if err != nil {
		return nil, shoppingListOutput{}, toolErr(err, "shopping_list_create")
	}
	return addShoppingItems(user.ID, id, items, "shopping_list_create")
}

func toolShoppingListUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingListUpdateInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	_, current, err := getShoppingListOutput(user.ID, id)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if current.ShoppingList.UserID != user.ID {
		return nil, shoppingListOutput{}, errNotOwner
	}

	if in.Name != nil || in.Description != nil {
		input := planning.ShoppingListInput{Name: current.ShoppingList.Name, Description: current.ShoppingList.Description}
		if in.Name != nil {
			input.Name = *in.Name
		}
		if in.Description != nil {
			input.Description = *in.Description
		}
		input.Normalize()
		if ok, err := input.IsValid(); !ok {
			return nil, shoppingListOutput{}, err
		}
		if err := planning.R().UpdateShoppingList(user.ID, id, input); err != nil {
			return nil, shoppingListOutput{}, toolErr(err, "shopping_list_update")
		}
	}
	if in.Archived != nil {
		if err := planning.R().SetShoppingListArchived(user.ID, id, *in.Archived); err != nil {
			return nil, shoppingListOutput{}, toolErr(err, "shopping_list_update")
		}
	}
	return getShoppingListOutput(user.ID, id)
}

func toolShoppingListDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingListIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, deleteOutput{}, err
	}
	if err := planning.R().DeleteShoppingList(user.ID, id); err != nil {
		return nil, deleteOutput{}, toolErr(err, "shopping_list_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}

func toolShoppingItemsAdd(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingItemsAddInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	listID, err := parseID("shoppingListId", in.ShoppingListID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if len(in.Items) == 0 {
		return nil, shoppingListOutput{}, errors.New("items is empty")
	}
	items := make([]planning.ShoppingListItemInput, 0, len(in.Items))
	for _, it := range in.Items {
		item := planning.ShoppingListItemInput{Name: it.Name, Quantity: it.Quantity, Unit: it.Unit}
		item.Normalize()
		if ok, err := item.IsValid(); !ok {
			return nil, shoppingListOutput{}, err
		}
		items = append(items, item)
	}
	return addShoppingItems(user.ID, listID, items, "shopping_list_items_add")
}

func toolShoppingItemUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingItemUpdateInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	listID, err := parseID("shoppingListId", in.ShoppingListID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	itemID, err := parseID("itemId", in.ItemID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, shoppingListOutput{}, planning.ErrShoppingItemNameRequired
	}
	patch := planning.ShoppingListItemPatch{Name: in.Name, Quantity: in.Quantity, Unit: in.Unit, Checked: in.Checked}
	if err := planning.R().UpdateShoppingListItem(user.ID, listID, itemID, patch); err != nil {
		return nil, shoppingListOutput{}, toolErr(err, "shopping_list_item_update")
	}
	return getShoppingListOutput(user.ID, listID)
}

func toolShoppingItemRemove(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingItemIDInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	listID, err := parseID("shoppingListId", in.ShoppingListID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	itemID, err := parseID("itemId", in.ItemID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if err := planning.R().RemoveShoppingListItem(user.ID, listID, itemID); err != nil {
		return nil, shoppingListOutput{}, toolErr(err, "shopping_list_item_remove")
	}
	return getShoppingListOutput(user.ID, listID)
}

func toolShoppingRecipeAdd(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingRecipeAddInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	listID, err := parseID("shoppingListId", in.ShoppingListID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	recipeID, err := parseID("recipeId", in.RecipeID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if in.Servings != nil && *in.Servings <= 0 {
		return nil, shoppingListOutput{}, errors.New("servings must be positive")
	}
	rec, _, found, err := recipes.R().GetSharedRecipe(user.ID, recipeID)
	if err != nil {
		return nil, shoppingListOutput{}, toolErr(err, "shopping_list_add_recipe")
	}
	if !found {
		return nil, shoppingListOutput{}, errors.New("recipe not found")
	}
	return addShoppingItems(user.ID, listID, shopping.RecipeItems(rec, in.Servings), "shopping_list_add_recipe")
}

func toolShoppingRecipeRemove(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingRecipeIDInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	listID, err := parseID("shoppingListId", in.ShoppingListID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	recipeID, err := parseID("recipeId", in.RecipeID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	if _, err := planning.R().RemoveShoppingListItemsByRecipe(user.ID, listID, recipeID); err != nil {
		return nil, shoppingListOutput{}, toolErr(err, "shopping_list_remove_recipe")
	}
	return getShoppingListOutput(user.ID, listID)
}

func toolShoppingMealPlanAdd(ctx context.Context, _ *mcpsdk.CallToolRequest, in shoppingMealPlanAddInput) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, shoppingListOutput{}, errUnauthenticated
	}
	listID, err := parseID("shoppingListId", in.ShoppingListID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	_, items, err := mealPlanItems(user.ID, in.MealPlanID)
	if err != nil {
		return nil, shoppingListOutput{}, err
	}
	return addShoppingItems(user.ID, listID, items, "shopping_list_add_meal_plan")
}

// --- helpers -------------------------------------------------------------------

func getShoppingListOutput(userID, id uuid.UUID) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	list, found, err := planning.R().GetShoppingList(userID, id)
	if err != nil {
		return nil, shoppingListOutput{}, toolErr(err, "shopping_list_get")
	}
	if !found {
		return nil, shoppingListOutput{}, planning.ErrShoppingListNotFound
	}
	return nil, shoppingListOutput{ShoppingList: list.ShoppingList, Items: list.Items}, nil
}

func addShoppingItems(userID, listID uuid.UUID, items []planning.ShoppingListItemInput, op string) (*mcpsdk.CallToolResult, shoppingListOutput, error) {
	if _, err := planning.R().AddShoppingListItems(userID, listID, items); err != nil {
		return nil, shoppingListOutput{}, toolErr(err, op)
	}
	return getShoppingListOutput(userID, listID)
}

// mealPlanItems returns the name of a meal plan and the ingredients to buy for it.
func mealPlanItems(userID uuid.UUID, rawID string) (string, []planning.ShoppingListItemInput, error) {
	id, err := parseID("mealPlanId", rawID)
	if err != nil {
		return "", nil, err
	}
	_, plan, err := getMealPlanOutput(userID, id)
	if err != nil {
		return "", nil, err
	}
	items, err := shopping.MealPlanItems(userID, plan.MealPlan)
	if err != nil {
		return "", nil, toolErr(err, "meal_plan_items")
	}
	return plan.MealPlan.Name, items, nil
}
