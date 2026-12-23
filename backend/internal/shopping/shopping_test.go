package shopping

import (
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
		items, err := MealPlanItems(actor, plan)
		if err != nil || len(items) != want {
			t.Errorf("owner=%v: err=%v items=%d, want %d", actor == owner, err, len(items), want)
		}
	}
}

// TestRecipeItemsServings: a recipe without servings must not send 0, which the database refuses.
func TestRecipeItemsServings(t *testing.T) {
	rec := recipes.RecipeWithRelations{Ingredients: []recipes.RecipeIngredient{{Name: "Egg"}}}
	if got := RecipeItems(rec, nil)[0].SourceRecipeServings; got != nil {
		t.Errorf("no servings: got %d, want nil", *got)
	}
	four := 4
	if got := RecipeItems(rec, &four)[0].SourceRecipeServings; got == nil || *got != 4 {
		t.Errorf("explicit servings: got %v, want 4", got)
	}
}
