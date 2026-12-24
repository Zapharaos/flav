package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// errCollectionNotOwned refuses a change to a collection that is not the user's, readable or not.
var errCollectionNotOwned = errors.New("collection not found among the user's own collections, the only ones that can be changed here")

// --- inputs / outputs ----------------------------------------------------------

type collectionListInput struct {
	Source string `json:"source,omitempty" jsonschema:"Filter by origin: mine, family or shared (by another user); omit for all"`
	Query  string `json:"query,omitempty" jsonschema:"Free-text search over name and description"`
	Limit  uint64 `json:"limit,omitempty" jsonschema:"Page size, default 25, max 200"`
	Offset uint64 `json:"offset,omitempty" jsonschema:"Number of items to skip for pagination"`
}

type collectionCreateInput struct {
	Name        string   `json:"name" jsonschema:"Name, unique among the user's collections"`
	Description string   `json:"description,omitempty"`
	Private     bool     `json:"private,omitempty" jsonschema:"When true, keep it visible to the user only (not any of their families)"`
	FamilyIDs   []string `json:"familyIds,omitempty" jsonschema:"Family ids (UUIDs, see family_list) to share it with; omit to share with the user's default families, ignored when private is true"`
}

type collectionUpdateInput struct {
	ID          string  `json:"id" jsonschema:"The collection id (UUID)"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

type collectionIDInput struct {
	ID string `json:"id" jsonschema:"The collection id (UUID)"`
}

type collectionRecipesInput struct {
	CollectionID string   `json:"collectionId" jsonschema:"The collection id (UUID)"`
	RecipeIDs    []string `json:"recipeIds" jsonschema:"Recipe ids (UUIDs), at least one"`
}

type collectionListOutput struct {
	Collections []recipes.Collection `json:"collections"`
	Total       int64                `json:"total"`
}

type collectionOutput struct {
	Collection recipes.Collection `json:"collection"`
}

// --- handlers ------------------------------------------------------------------

func toolCollectionList(ctx context.Context, _ *mcpsdk.CallToolRequest, in collectionListInput) (*mcpsdk.CallToolResult, collectionListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, collectionListOutput{}, errUnauthenticated
	}
	sources, err := parseSource(in.Source)
	if err != nil {
		return nil, collectionListOutput{}, err
	}
	list, total, err := recipes.R().ListCollections(user.ID, recipes.CollectionListFilter{
		Sources: sources, Search: in.Query, Limit: in.Limit, Offset: in.Offset,
	})
	if err != nil {
		return nil, collectionListOutput{}, toolErr(err, "collection_list")
	}
	return nil, collectionListOutput{Collections: list, Total: total}, nil
}

func toolCollectionCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in collectionCreateInput) (*mcpsdk.CallToolResult, collectionOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, collectionOutput{}, errUnauthenticated
	}
	familyIDs, err := parseFamilyIDs(user.ID, in.Private, in.FamilyIDs)
	if err != nil {
		return nil, collectionOutput{}, err
	}
	input := recipes.CollectionInput{Name: in.Name, Description: in.Description, FamilyIDs: familyIDs}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, collectionOutput{}, err
	}
	id, err := recipes.R().CreateCollection(user.ID, input)
	if err != nil {
		return nil, collectionOutput{}, collectionErr(err, "collection_create")
	}
	return getOwnCollection(user.ID, id)
}

func toolCollectionUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in collectionUpdateInput) (*mcpsdk.CallToolResult, collectionOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, collectionOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, collectionOutput{}, err
	}
	_, current, err := getOwnCollection(user.ID, id)
	if err != nil {
		return nil, collectionOutput{}, err
	}
	// Without FamilyIDs, the shares are left as they are.
	input := recipes.CollectionInput{Name: current.Collection.Name, Description: current.Collection.Description}
	if in.Name != nil {
		input.Name = *in.Name
	}
	if in.Description != nil {
		input.Description = *in.Description
	}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, collectionOutput{}, err
	}
	if err := recipes.R().UpdateCollection(user.ID, id, input); err != nil {
		return nil, collectionOutput{}, collectionErr(err, "collection_update")
	}
	return getOwnCollection(user.ID, id)
}

func toolCollectionDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in collectionIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, deleteOutput{}, err
	}
	if err := recipes.R().DeleteCollection(user.ID, id); err != nil {
		return nil, deleteOutput{}, collectionErr(err, "collection_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}

func toolCollectionAddRecipes(ctx context.Context, _ *mcpsdk.CallToolRequest, in collectionRecipesInput) (*mcpsdk.CallToolResult, collectionOutput, error) {
	return changeCollectionRecipes(ctx, in, recipes.R().AddRecipeToCollection, "collection_add_recipes")
}

func toolCollectionRemoveRecipes(ctx context.Context, _ *mcpsdk.CallToolRequest, in collectionRecipesInput) (*mcpsdk.CallToolResult, collectionOutput, error) {
	return changeCollectionRecipes(ctx, in, recipes.R().RemoveRecipeFromCollection, "collection_remove_recipes")
}

// --- helpers -------------------------------------------------------------------

// changeCollectionRecipes applies change to each recipe. It may stop halfway, but both changes
// are idempotent: the agent can send the same call again once the wrong id is out.
func changeCollectionRecipes(ctx context.Context, in collectionRecipesInput, change func(userID, collectionID, recipeID uuid.UUID) error, op string) (*mcpsdk.CallToolResult, collectionOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, collectionOutput{}, errUnauthenticated
	}
	collectionID, err := parseID("collectionId", in.CollectionID)
	if err != nil {
		return nil, collectionOutput{}, err
	}
	if len(in.RecipeIDs) == 0 {
		return nil, collectionOutput{}, errors.New("recipeIds is empty")
	}
	ids := make([]uuid.UUID, 0, len(in.RecipeIDs))
	for _, raw := range in.RecipeIDs {
		id, err := parseID("recipeIds entry", raw)
		if err != nil {
			return nil, collectionOutput{}, err
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		if err := change(user.ID, collectionID, id); errors.Is(err, recipes.ErrNotFound) {
			return nil, collectionOutput{}, fmt.Errorf("recipe %s not found among the user's own recipes, the only ones a collection can hold", id)
		} else if err != nil {
			return nil, collectionOutput{}, collectionErr(err, op)
		}
	}
	return getOwnCollection(user.ID, collectionID)
}

func getOwnCollection(userID, id uuid.UUID) (*mcpsdk.CallToolResult, collectionOutput, error) {
	collection, found, err := recipes.R().GetCollection(userID, id)
	if err != nil {
		return nil, collectionOutput{}, toolErr(err, "collection_get")
	}
	if !found || collection.UserID != userID {
		return nil, collectionOutput{}, errCollectionNotOwned
	}
	return nil, collectionOutput{Collection: collection}, nil
}

// collectionErr is toolErr for a change to a collection, which only its owner can make.
func collectionErr(err error, op string) error {
	if errors.Is(err, recipes.ErrCollectionNotFound) {
		return errCollectionNotOwned
	}
	return toolErr(err, op)
}
