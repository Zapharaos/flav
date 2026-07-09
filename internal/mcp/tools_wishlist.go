package mcp

import (
	"context"
	"errors"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Zapharaos/flav-backend/internal/planning"
	"github.com/Zapharaos/flav-backend/internal/wishlist"
	"github.com/google/uuid"
)

// --- inputs / outputs ----------------------------------------------------------

type wishListListInput struct {
	Archived bool `json:"archived,omitempty" jsonschema:"List archived wish lists instead of active ones"`
}

type wishListListOutput struct {
	WishLists []wishlist.WishList `json:"wishLists"`
}

type wishListIDInput struct {
	ID string `json:"id" jsonschema:"The wish list id (UUID)"`
}

type wishListGetInput struct {
	ID        string `json:"id" jsonschema:"The wish list id (UUID)"`
	Fulfilled bool   `json:"fulfilled,omitempty" jsonschema:"List fulfilled (done) wishes instead of active ones"`
}

type wishItemFulfillInput struct {
	ID        string `json:"id" jsonschema:"The wish list id (UUID)"`
	ItemID    string `json:"itemId" jsonschema:"The wish (item) id (UUID)"`
	Fulfilled bool   `json:"fulfilled" jsonschema:"true to mark done, false to reactivate"`
}

type wishListCreateInput struct {
	Name          string `json:"name" jsonschema:"Wish list name (unique per user, case-insensitive)"`
	Description   string `json:"description,omitempty" jsonschema:"Optional description"`
	FamilyPrivate bool   `json:"familyPrivate,omitempty" jsonschema:"When true, hide this list from your family group"`
}

type wishListUpdateInput struct {
	ID            string `json:"id" jsonschema:"The wish list id (UUID) to update"`
	Name          string `json:"name" jsonschema:"New name"`
	Description   string `json:"description,omitempty" jsonschema:"New description"`
	FamilyPrivate bool   `json:"familyPrivate,omitempty" jsonschema:"When true, hide this list from your family group"`
}

type wishListArchiveInput struct {
	ID       string `json:"id" jsonschema:"The wish list id (UUID)"`
	Archived bool   `json:"archived" jsonschema:"true to archive, false to restore"`
}

type wishListItemAddInput struct {
	ID       string `json:"id" jsonschema:"The wish list id (UUID)"`
	RecipeID string `json:"recipeId,omitempty" jsonschema:"A recipe id (UUID) accessible to the list owner; omit for a free-text wish"`
	Label    string `json:"label,omitempty" jsonschema:"Free-text wish (e.g. 'craving sushi'); required when recipeId is omitted"`
	Note     string `json:"note,omitempty" jsonschema:"Optional annotation"`
}

type wishListItemRefInput struct {
	ID     string `json:"id" jsonschema:"The wish list id (UUID)"`
	ItemID string `json:"itemId" jsonschema:"The wish (item) id (UUID)"`
}

type wishToMealPlanInput struct {
	ID         string `json:"id" jsonschema:"The wish list id (UUID)"`
	ItemID     string `json:"itemId" jsonschema:"The wish (item) id (UUID)"`
	MealPlanID string `json:"mealPlanId" jsonschema:"The target meal plan id (UUID) you can edit"`
	Fulfill    bool   `json:"fulfill,omitempty" jsonschema:"Also mark the wish done on its list (kept as history, not deleted)"`
}

type wishListOutput struct {
	WishList wishlist.WishListDetail `json:"wishList"`
}

type wishToMealPlanOutput struct {
	Fulfilled bool                    `json:"fulfilled"`
	MealPlan  planning.MealPlanDetail `json:"mealPlan"`
}

// --- handlers ------------------------------------------------------------------

func toolWishListList(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListListInput) (*mcpsdk.CallToolResult, wishListListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListListOutput{}, errUnauthenticated
	}
	lists, err := wishlist.R().ListWishLists(user.ID, wishlist.WishListListFilter{Archived: in.Archived})
	if err != nil {
		return nil, wishListListOutput{}, toolErr(err, "wishlist_list")
	}
	return nil, wishListListOutput{WishLists: lists}, nil
}

func toolWishListGet(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListGetInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishListOutput{}, errInvalidWishListID(in.ID)
	}
	detail, found, err := wishlist.R().GetWishList(user.ID, id, in.Fulfilled)
	if err != nil {
		return nil, wishListOutput{}, toolErr(err, "wishlist_get")
	}
	if !found {
		return nil, wishListOutput{}, errors.New("wish list not found")
	}
	return nil, wishListOutput{WishList: detail}, nil
}

func toolWishListFulfillItem(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishItemFulfillInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	listID, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishListOutput{}, errInvalidWishListID(in.ID)
	}
	itemID, err := uuid.Parse(in.ItemID)
	if err != nil {
		return nil, wishListOutput{}, errors.New("invalid itemId")
	}
	if err := wishlist.R().SetWishListItemFulfilled(user.ID, listID, itemID, in.Fulfilled); err != nil {
		return nil, wishListOutput{}, wishItemToolErr(err, "wishlist_fulfill_item")
	}
	return getWishListOutput(user.ID, listID)
}

func toolWishListCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListCreateInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	input := wishlist.WishListInput{Name: in.Name, Description: in.Description, FamilyPrivate: in.FamilyPrivate}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, wishListOutput{}, err
	}
	id, err := wishlist.R().CreateWishList(user.ID, input)
	if err != nil {
		return nil, wishListOutput{}, toolErr(err, "wishlist_create")
	}
	return getWishListOutput(user.ID, id)
}

func toolWishListUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListUpdateInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishListOutput{}, errInvalidWishListID(in.ID)
	}
	input := wishlist.WishListInput{Name: in.Name, Description: in.Description, FamilyPrivate: in.FamilyPrivate}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, wishListOutput{}, err
	}
	if err := wishlist.R().UpdateWishList(user.ID, id, input); err != nil {
		if errors.Is(err, wishlist.ErrWishListNotFound) {
			return nil, wishListOutput{}, errors.New("wish list not found")
		}
		return nil, wishListOutput{}, toolErr(err, "wishlist_update")
	}
	return getWishListOutput(user.ID, id)
}

func toolWishListDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, deleteOutput{}, errInvalidWishListID(in.ID)
	}
	if err := wishlist.R().DeleteWishList(user.ID, id); err != nil {
		if errors.Is(err, wishlist.ErrWishListNotFound) {
			return nil, deleteOutput{}, errors.New("wish list not found")
		}
		return nil, deleteOutput{}, toolErr(err, "wishlist_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}

func toolWishListArchive(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListArchiveInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishListOutput{}, errInvalidWishListID(in.ID)
	}
	if err := wishlist.R().SetWishListArchived(user.ID, id, in.Archived); err != nil {
		switch {
		case errors.Is(err, wishlist.ErrWishListNotFound):
			return nil, wishListOutput{}, errors.New("wish list not found")
		case errors.Is(err, wishlist.ErrWishListNameConflict):
			return nil, wishListOutput{}, wishlist.ErrWishListNameConflict
		default:
			return nil, wishListOutput{}, toolErr(err, "wishlist_archive")
		}
	}
	return getWishListOutput(user.ID, id)
}

func toolWishListAddItem(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListItemAddInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	listID, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishListOutput{}, errInvalidWishListID(in.ID)
	}
	input := wishlist.WishListItemInput{Label: in.Label, Note: in.Note}
	if in.RecipeID != "" {
		rid, err := uuid.Parse(in.RecipeID)
		if err != nil {
			return nil, wishListOutput{}, errors.New("invalid recipeId")
		}
		input.RecipeID = &rid
	}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, wishListOutput{}, err
	}
	if _, err := wishlist.R().AddWishListItem(user.ID, listID, input); err != nil {
		return nil, wishListOutput{}, wishItemToolErr(err, "wishlist_add_item")
	}
	return getWishListOutput(user.ID, listID)
}

func toolWishListRemoveItem(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishListItemRefInput) (*mcpsdk.CallToolResult, wishListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishListOutput{}, errUnauthenticated
	}
	listID, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishListOutput{}, errInvalidWishListID(in.ID)
	}
	itemID, err := uuid.Parse(in.ItemID)
	if err != nil {
		return nil, wishListOutput{}, errors.New("invalid itemId")
	}
	if err := wishlist.R().RemoveWishListItem(user.ID, listID, itemID); err != nil {
		return nil, wishListOutput{}, wishItemToolErr(err, "wishlist_remove_item")
	}
	return getWishListOutput(user.ID, listID)
}

func toolWishListToMealPlan(ctx context.Context, _ *mcpsdk.CallToolRequest, in wishToMealPlanInput) (*mcpsdk.CallToolResult, wishToMealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, wishToMealPlanOutput{}, errUnauthenticated
	}
	listID, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, wishToMealPlanOutput{}, errInvalidWishListID(in.ID)
	}
	itemID, err := uuid.Parse(in.ItemID)
	if err != nil {
		return nil, wishToMealPlanOutput{}, errors.New("invalid itemId")
	}
	mealPlanID, err := uuid.Parse(in.MealPlanID)
	if err != nil {
		return nil, wishToMealPlanOutput{}, errors.New("invalid mealPlanId")
	}

	// Resolve the wish (recipe or free text) by reading the accessible list's active items.
	detail, found, err := wishlist.R().GetWishList(user.ID, listID, false)
	if err != nil {
		return nil, wishToMealPlanOutput{}, toolErr(err, "wishlist_add_to_meal_plan")
	}
	if !found {
		return nil, wishToMealPlanOutput{}, errors.New("wish list not found")
	}
	var item *wishlist.WishListItem
	for i := range detail.Items {
		if detail.Items[i].ID == itemID {
			item = &detail.Items[i]
			break
		}
	}
	if item == nil {
		return nil, wishToMealPlanOutput{}, errors.New("wish not found")
	}

	entry := planning.MealPlanEntryInput{RecipeID: item.RecipeID, Label: item.Label}
	if _, err := planning.R().AddMealPlanEntry(user.ID, mealPlanID, entry); err != nil {
		return nil, wishToMealPlanOutput{}, toolErr(err, "wishlist_add_to_meal_plan")
	}

	fulfilled := false
	if in.Fulfill {
		if err := wishlist.R().SetWishListItemFulfilled(user.ID, listID, itemID, true); err != nil {
			return nil, wishToMealPlanOutput{}, wishItemToolErr(err, "wishlist_add_to_meal_plan")
		}
		fulfilled = true
	}

	plan, found, err := planning.R().GetMealPlan(user.ID, mealPlanID)
	if err != nil || !found {
		return nil, wishToMealPlanOutput{}, toolErr(err, "wishlist_add_to_meal_plan")
	}
	return nil, wishToMealPlanOutput{Fulfilled: fulfilled, MealPlan: plan}, nil
}

// --- helpers -------------------------------------------------------------------

// getWishListOutput loads a wish list the user can access and wraps it for a tool result.
func getWishListOutput(userID, id uuid.UUID) (*mcpsdk.CallToolResult, wishListOutput, error) {
	detail, found, err := wishlist.R().GetWishList(userID, id, false)
	if err != nil {
		return nil, wishListOutput{}, toolErr(err, "wishlist_get")
	}
	if !found {
		return nil, wishListOutput{}, errors.New("wish list not found")
	}
	return nil, wishListOutput{WishList: detail}, nil
}

// errInvalidWishListID is the shared "invalid id" error for wish-list tools.
func errInvalidWishListID(id string) error {
	return errors.New("invalid wish list id: " + id)
}

// wishItemToolErr maps wish-item mutation errors to friendly tool errors.
func wishItemToolErr(err error, op string) error {
	switch {
	case errors.Is(err, wishlist.ErrWishListNotFound):
		return errors.New("wish list not found")
	case errors.Is(err, wishlist.ErrWishItemNotFound):
		return errors.New("wish not found")
	case errors.Is(err, wishlist.ErrWishItemInvalid):
		return wishlist.ErrWishItemInvalid
	case errors.Is(err, wishlist.ErrForbidden):
		return wishlist.ErrForbidden
	default:
		return toolErr(err, op)
	}
}
