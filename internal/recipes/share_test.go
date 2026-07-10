package recipes

import (
	"testing"

	"github.com/google/uuid"
)

func TestIsValidSharePermission(t *testing.T) {
	for _, p := range []string{SharePermRead, SharePermEdit} {
		if !IsValidSharePermission(p) {
			t.Errorf("%q should be valid", p)
		}
	}
	for _, p := range []string{"", "owner", "admin", "write"} {
		if IsValidSharePermission(p) {
			t.Errorf("%q should be invalid", p)
		}
	}
}

func TestPermissionRankOrdering(t *testing.T) {
	if !(permissionRank(permOwner) > permissionRank(SharePermEdit) &&
		permissionRank(SharePermEdit) > permissionRank(SharePermRead) &&
		permissionRank(SharePermRead) > permissionRank("")) {
		t.Fatal("permission ranks must order owner > edit > read > none")
	}
}

func TestPermissionFromRank(t *testing.T) {
	if permissionFromRank(2) != SharePermEdit {
		t.Errorf("rank 2 should map to edit")
	}
	if permissionFromRank(1) != SharePermRead {
		t.Errorf("rank 1 should map to read")
	}
}

func TestRecipeToInput(t *testing.T) {
	stepID := uuid.New()
	rec := RecipeWithRelations{
		Recipe: Recipe{
			Title:           "Tarte",
			Description:     "desc",
			Servings:        4,
			PrepTimeMinutes: 15,
			CookTimeMinutes: 30,
			Difficulty:      DifficultyMedium,
			PriceLevel:      PriceMedium,
			Status:          StatusPublished,
			Note:            "note",
			Nutrition:       Nutrition{CaloriesKcal: fp(250)},
		},
		Cuisine:     &Reference{Name: "French", Kind: KindCuisine},
		Ingredients: []RecipeIngredient{{Name: "flour", Quantity: fp(200), Unit: "g", Note: "sifted"}},
		Utensils:    []RecipeUtensil{{Name: "whisk"}, {Name: "bowl"}},
		Steps:       []RecipeStep{{ID: stepID, Title: "Mix", Instruction: "Mix it", DurationMinutes: 5}},
		Tags:        []Reference{{Name: "sweet"}},
		Images:      []RecipeImage{{FileName: "x.jpg"}},
	}

	in := recipeToInput(rec)

	if in.Title != "Tarte" || in.Cuisine != "French" || in.Status != StatusPublished {
		t.Errorf("scalars not copied: %+v", in)
	}
	// The source's family grants belong to its original owner: the copy must not inherit
	// them, and a nil FamilyIDs makes Create apply the new owner's default.
	if in.FamilyIDs != nil {
		t.Errorf("family grants must not be copied, got %v", *in.FamilyIDs)
	}
	if in.CaloriesKcal == nil || *in.CaloriesKcal != 250 {
		t.Errorf("nutrition not copied: %+v", in.Nutrition)
	}
	if len(in.Ingredients) != 1 || in.Ingredients[0].Name != "flour" || in.Ingredients[0].Unit != "g" {
		t.Errorf("ingredients not copied: %+v", in.Ingredients)
	}
	if len(in.Utensils) != 2 || in.Utensils[0].Name != "whisk" {
		t.Errorf("utensils not copied: %+v", in.Utensils)
	}
	if len(in.Tags) != 1 || in.Tags[0] != "sweet" {
		t.Errorf("references not copied: tags=%+v", in.Tags)
	}
	// Steps are copied by content but must NOT carry their source ids (they belong
	// to the original recipe), so Create inserts fresh rows.
	if len(in.Steps) != 1 || in.Steps[0].ID != nil || in.Steps[0].Instruction != "Mix it" {
		t.Errorf("steps not remapped: %+v", in.Steps)
	}
}
