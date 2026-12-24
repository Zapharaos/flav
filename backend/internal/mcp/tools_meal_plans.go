package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// --- inputs / outputs ----------------------------------------------------------

// planningListInput filters the meal plans and the shopping lists alike.
type planningListInput struct {
	Source   string `json:"source,omitempty" jsonschema:"Filter by origin: mine, family or shared (by another user); omit for all"`
	Archived bool   `json:"archived,omitempty" jsonschema:"true for the archived ones, instead of the active ones"`
}

type mealPlanIDInput struct {
	ID string `json:"id" jsonschema:"The meal plan id (UUID)"`
}

type mealPlanCreateInput struct {
	Name        string   `json:"name" jsonschema:"Name, unique among the user's active meal plans"`
	Description string   `json:"description,omitempty"`
	Private     bool     `json:"private,omitempty" jsonschema:"When true, keep it visible to the user only (not any of their families)"`
	FamilyIDs   []string `json:"familyIds,omitempty" jsonschema:"Family ids (UUIDs, see family_list) to share it with; omit to share with the user's default families, ignored when private is true"`
}

type mealPlanUpdateInput struct {
	ID          string  `json:"id" jsonschema:"The meal plan id (UUID)"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Archived    *bool   `json:"archived,omitempty" jsonschema:"true to archive, false to restore"`
}

type mealPlanEntryAddInput struct {
	MealPlanID  string `json:"mealPlanId" jsonschema:"The meal plan id (UUID)"`
	RecipeID    string `json:"recipeId,omitempty" jsonschema:"A recipe id (UUID) the owner of the plan can access; omit for a free-text entry"`
	Label       string `json:"label,omitempty" jsonschema:"Free text (e.g. 'leftovers'); required when recipeId is omitted"`
	ScheduledAt string `json:"scheduledAt,omitempty" jsonschema:"Planned date and time with its offset (RFC 3339), e.g. 2026-12-24T19:00:00+01:00"`
	Servings    *int   `json:"servings,omitempty" jsonschema:"Number of persons; omit to use the servings of the recipe"`
}

type mealPlanEntryUpdateInput struct {
	MealPlanID  string  `json:"mealPlanId" jsonschema:"The meal plan id (UUID)"`
	EntryID     string  `json:"entryId" jsonschema:"The entry id (UUID)"`
	RecipeID    *string `json:"recipeId,omitempty" jsonschema:"New recipe id (UUID); empty string removes the recipe, a label is then required"`
	Label       *string `json:"label,omitempty"`
	ScheduledAt *string `json:"scheduledAt,omitempty" jsonschema:"New date and time with its offset (RFC 3339); empty string removes the date"`
	Servings    *int    `json:"servings,omitempty" jsonschema:"New number of persons; 0 goes back to the servings of the recipe"`
	Cooked      *bool   `json:"cooked,omitempty" jsonschema:"Tick or untick the entry as cooked"`
}

type mealPlanEntryIDInput struct {
	MealPlanID string `json:"mealPlanId" jsonschema:"The meal plan id (UUID)"`
	EntryID    string `json:"entryId" jsonschema:"The entry id (UUID)"`
}

type mealPlanListOutput struct {
	MealPlans []planning.MealPlan `json:"mealPlans"`
}

type mealPlanOutput struct {
	MealPlan planning.MealPlanDetail `json:"mealPlan"`
}

// --- handlers ------------------------------------------------------------------

func toolMealPlanList(ctx context.Context, _ *mcpsdk.CallToolRequest, in planningListInput) (*mcpsdk.CallToolResult, mealPlanListOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, mealPlanListOutput{}, errUnauthenticated
	}
	sources, err := parseSource(in.Source)
	if err != nil {
		return nil, mealPlanListOutput{}, err
	}
	list, err := planning.R().ListMealPlans(user.ID, planning.MealPlanListFilter{Archived: in.Archived, Sources: sources})
	if err != nil {
		return nil, mealPlanListOutput{}, toolErr(err, "meal_plan_list")
	}
	return nil, mealPlanListOutput{MealPlans: list}, nil
}

func toolMealPlanGet(ctx context.Context, _ *mcpsdk.CallToolRequest, in mealPlanIDInput) (*mcpsdk.CallToolResult, mealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, mealPlanOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	return getMealPlanOutput(user.ID, id)
}

func toolMealPlanCreate(ctx context.Context, _ *mcpsdk.CallToolRequest, in mealPlanCreateInput) (*mcpsdk.CallToolResult, mealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, mealPlanOutput{}, errUnauthenticated
	}
	familyIDs, err := parseFamilyIDs(user.ID, in.Private, in.FamilyIDs)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	input := planning.MealPlanInput{Name: in.Name, Description: in.Description, FamilyIDs: familyIDs}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, mealPlanOutput{}, err
	}
	id, err := planning.R().CreateMealPlan(user.ID, input)
	if err != nil {
		return nil, mealPlanOutput{}, toolErr(err, "meal_plan_create")
	}
	return getMealPlanOutput(user.ID, id)
}

func toolMealPlanUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in mealPlanUpdateInput) (*mcpsdk.CallToolResult, mealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, mealPlanOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	_, current, err := getMealPlanOutput(user.ID, id)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	if current.MealPlan.UserID != user.ID {
		return nil, mealPlanOutput{}, errNotOwner
	}

	if in.Name != nil || in.Description != nil {
		input := planning.MealPlanInput{Name: current.MealPlan.Name, Description: current.MealPlan.Description}
		if in.Name != nil {
			input.Name = *in.Name
		}
		if in.Description != nil {
			input.Description = *in.Description
		}
		input.Normalize()
		if ok, err := input.IsValid(); !ok {
			return nil, mealPlanOutput{}, err
		}
		if err := planning.R().UpdateMealPlan(user.ID, id, input); err != nil {
			return nil, mealPlanOutput{}, toolErr(err, "meal_plan_update")
		}
	}
	if in.Archived != nil {
		if err := planning.R().SetMealPlanArchived(user.ID, id, *in.Archived); err != nil {
			return nil, mealPlanOutput{}, toolErr(err, "meal_plan_update")
		}
	}
	return getMealPlanOutput(user.ID, id)
}

func toolMealPlanDelete(ctx context.Context, _ *mcpsdk.CallToolRequest, in mealPlanIDInput) (*mcpsdk.CallToolResult, deleteOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, deleteOutput{}, errUnauthenticated
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, deleteOutput{}, err
	}
	if err := planning.R().DeleteMealPlan(user.ID, id); err != nil {
		return nil, deleteOutput{}, toolErr(err, "meal_plan_delete")
	}
	return nil, deleteOutput{Deleted: true}, nil
}

func toolMealPlanEntryAdd(ctx context.Context, _ *mcpsdk.CallToolRequest, in mealPlanEntryAddInput) (*mcpsdk.CallToolResult, mealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, mealPlanOutput{}, errUnauthenticated
	}
	planID, err := parseID("mealPlanId", in.MealPlanID)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	input := planning.MealPlanEntryInput{Label: in.Label, Servings: in.Servings}
	if input.RecipeID, err = parseOptID("recipeId", in.RecipeID); err != nil {
		return nil, mealPlanOutput{}, err
	}
	if input.ScheduledAt, err = parseOptTime("scheduledAt", in.ScheduledAt); err != nil {
		return nil, mealPlanOutput{}, err
	}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		return nil, mealPlanOutput{}, err
	}
	if _, err := planning.R().AddMealPlanEntry(user.ID, planID, input); err != nil {
		return nil, mealPlanOutput{}, mealPlanRecipeErr(err, "meal_plan_entry_add")
	}
	return getMealPlanOutput(user.ID, planID)
}

func toolMealPlanEntryUpdate(ctx context.Context, _ *mcpsdk.CallToolRequest, in mealPlanEntryUpdateInput) (*mcpsdk.CallToolResult, mealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, mealPlanOutput{}, errUnauthenticated
	}
	planID, err := parseID("mealPlanId", in.MealPlanID)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	entryID, err := parseID("entryId", in.EntryID)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}

	// The repository replaces the whole entry: start from the current one, so that what the
	// agent does not send is not lost.
	if in.RecipeID != nil || in.Label != nil || in.ScheduledAt != nil || in.Servings != nil {
		_, current, err := getMealPlanOutput(user.ID, planID)
		if err != nil {
			return nil, mealPlanOutput{}, err
		}
		i := slices.IndexFunc(current.MealPlan.Entries, func(e planning.MealPlanEntry) bool { return e.ID == entryID })
		if i < 0 {
			return nil, mealPlanOutput{}, planning.ErrMealPlanEntryNotFound
		}
		e := current.MealPlan.Entries[i]
		input := planning.MealPlanEntryInput{RecipeID: e.RecipeID, Label: e.Label, ScheduledAt: e.ScheduledAt, Servings: e.Servings}
		if in.RecipeID != nil {
			if input.RecipeID, err = parseOptID("recipeId", *in.RecipeID); err != nil {
				return nil, mealPlanOutput{}, err
			}
		}
		if in.Label != nil {
			input.Label = *in.Label
		}
		if in.ScheduledAt != nil {
			if input.ScheduledAt, err = parseOptTime("scheduledAt", *in.ScheduledAt); err != nil {
				return nil, mealPlanOutput{}, err
			}
		}
		if in.Servings != nil {
			input.Servings = in.Servings
			if *in.Servings == 0 {
				input.Servings = nil
			}
		}
		input.Normalize()
		if ok, err := input.IsValid(); !ok {
			return nil, mealPlanOutput{}, err
		}
		if err := planning.R().UpdateMealPlanEntry(user.ID, planID, entryID, input); err != nil {
			return nil, mealPlanOutput{}, mealPlanRecipeErr(err, "meal_plan_entry_update")
		}
	}
	if in.Cooked != nil {
		if err := planning.R().PatchMealPlanEntry(user.ID, planID, entryID, planning.MealPlanEntryPatch{Cooked: in.Cooked}); err != nil {
			return nil, mealPlanOutput{}, toolErr(err, "meal_plan_entry_update")
		}
	}
	return getMealPlanOutput(user.ID, planID)
}

func toolMealPlanEntryRemove(ctx context.Context, _ *mcpsdk.CallToolRequest, in mealPlanEntryIDInput) (*mcpsdk.CallToolResult, mealPlanOutput, error) {
	user, ok := userFromCtx(ctx)
	if !ok {
		return nil, mealPlanOutput{}, errUnauthenticated
	}
	planID, err := parseID("mealPlanId", in.MealPlanID)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	entryID, err := parseID("entryId", in.EntryID)
	if err != nil {
		return nil, mealPlanOutput{}, err
	}
	if err := planning.R().RemoveMealPlanEntry(user.ID, planID, entryID); err != nil {
		return nil, mealPlanOutput{}, toolErr(err, "meal_plan_entry_remove")
	}
	return getMealPlanOutput(user.ID, planID)
}

// --- helpers -------------------------------------------------------------------

// errNotOwner refuses to change the settings of a meal plan or shopping list of someone else.
// Its content may still be editable.
var errNotOwner = errors.New("only the owner can rename or archive it")

func getMealPlanOutput(userID, id uuid.UUID) (*mcpsdk.CallToolResult, mealPlanOutput, error) {
	plan, found, err := planning.R().GetMealPlan(userID, id)
	if err != nil {
		return nil, mealPlanOutput{}, toolErr(err, "meal_plan_get")
	}
	if !found {
		return nil, mealPlanOutput{}, planning.ErrMealPlanNotFound
	}
	return nil, mealPlanOutput{MealPlan: plan}, nil
}

// mealPlanRecipeErr is toolErr for writing an entry that is known to exist, or is new: "not
// found" is then about its recipe.
func mealPlanRecipeErr(err error, op string) error {
	if errors.Is(err, planning.ErrMealPlanEntryNotFound) {
		return errors.New("the owner of the meal plan has no access to this recipe")
	}
	return toolErr(err, op)
}

func parseID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid %s %q", field, raw)
	}
	return id, nil
}

// parseOptID is parseID for an optional id: nil when empty.
func parseOptID(field, raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := parseID(field, raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func parseOptTime(field, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("invalid %s %q: use a date and time with its offset, e.g. 2026-12-24T19:00:00+01:00", field, raw)
	}
	return &t, nil
}
