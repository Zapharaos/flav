package handlers

import (
	"net/http/httptest"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/recipes/mocks"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
)

// TestMealPlanItemsSkipsOthersDrafts: recipes are resolved with the plan owner's access, so
// a member generating a list from a shared plan must not get the owner's draft ingredients.
func TestMealPlanItemsSkipsOthersDrafts(t *testing.T) {
	owner, member, recipeID := uuid.New(), uuid.New(), uuid.New()
	rec := recipes.RecipeWithRelations{
		Recipe:      recipes.Recipe{ID: recipeID, UserID: owner, Status: recipes.StatusDraft},
		Ingredients: []recipes.RecipeIngredient{{Name: "Egg"}},
	}
	repo := mocks.NewMockRepository(gomock.NewController(t))
	repo.EXPECT().GetSharedRecipe(owner, recipeID).Return(rec, "owner", true, nil).Times(2)
	defer recipes.ReplaceGlobals(repo)()

	var plan planning.MealPlanDetail
	plan.UserID = owner
	plan.Entries = []planning.MealPlanEntry{{RecipeID: &recipeID}}

	for actor, want := range map[uuid.UUID]int{owner: 1, member: 0} {
		items, ok := mealPlanItems(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), actor, plan)
		if !ok || len(items) != want {
			t.Errorf("owner=%v: ok=%v items=%d, want %d", actor == owner, ok, len(items), want)
		}
	}
}
