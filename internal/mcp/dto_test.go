package mcp

import (
	"context"
	"testing"
	"time"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

func fptr(f float64) *float64 { return &f }

func TestToRecipeDTO(t *testing.T) {
	stepID := uuid.New()
	rec := recipes.RecipeWithRelations{
		Recipe: recipes.Recipe{
			ID:               uuid.New(),
			Title:            "Chocolate mousse",
			Servings:         4,
			PrepTimeMinutes:  20,
			CookTimeMinutes:  0,
			RestTimeMinutes:  120,
			TotalTimeMinutes: 140,
			Difficulty:       recipes.DifficultyEasy,
			PriceLevel:       recipes.PriceLow,
			NutriScore:       "D",
			Status:           recipes.StatusPublished,
			Nutrition:        recipes.Nutrition{CaloriesKcal: fptr(320)},
			ModelTimes:       dbutils.ModelTimes{CreatedAt: time.Now(), UpdatedAt: time.Now()},
		},
		Cuisine:     &recipes.Reference{Name: "French"},
		Ingredients: []recipes.RecipeIngredient{{Name: "dark chocolate", Quantity: fptr(200), Unit: "g"}},
		Utensils:    []recipes.RecipeUtensil{{Name: "whisk", Note: "large"}},
		Steps:       []recipes.RecipeStep{{ID: stepID, Position: 0, Instruction: "Melt", DurationMinutes: 5}},
		Categories:  []recipes.Reference{{Name: "dessert"}},
		Tags:        []recipes.Reference{{Name: "veggie"}},
		Images:      []recipes.RecipeImage{{ID: uuid.New(), Role: recipes.ImageStep, FileName: "s.jpg", StepID: &stepID}},
	}

	d := toRecipeDTO(rec)

	if d.Title != "Chocolate mousse" || d.TotalTimeMinutes != 140 || d.Status != recipes.StatusPublished {
		t.Fatalf("scalar mapping wrong: %+v", d)
	}
	if d.Cuisine != "French" {
		t.Fatalf("cuisine = %q", d.Cuisine)
	}
	if d.CaloriesKcal == nil || *d.CaloriesKcal != 320 {
		t.Fatalf("calories not mapped: %v", d.CaloriesKcal)
	}
	if len(d.Ingredients) != 1 || d.Ingredients[0].Name != "dark chocolate" || d.Ingredients[0].Quantity == nil || *d.Ingredients[0].Quantity != 200 {
		t.Fatalf("ingredients mapping wrong: %+v", d.Ingredients)
	}
	if len(d.Utensils) != 1 || d.Utensils[0].Name != "whisk" || d.Utensils[0].Note != "large" {
		t.Fatalf("utensils = %v", d.Utensils)
	}
	if len(d.Steps) != 1 || d.Steps[0].ID != stepID.String() {
		t.Fatalf("steps = %+v", d.Steps)
	}
	if len(d.Categories) != 1 || d.Categories[0] != "dessert" || len(d.Tags) != 1 || d.Tags[0] != "veggie" {
		t.Fatalf("categories/tags = %v / %v", d.Categories, d.Tags)
	}
	if len(d.Images) != 1 || d.Images[0].Role != recipes.ImageStep || d.Images[0].StepID != stepID.String() {
		t.Fatalf("images = %+v", d.Images)
	}
	if d.CreatedAt == "" || d.UpdatedAt == "" {
		t.Fatalf("timestamps not formatted")
	}
}

func TestToRecipeDTOEmptyCollectionsAreNonNil(t *testing.T) {
	// The API contract returns [] (not null) for empty collections.
	d := toRecipeDTO(recipes.RecipeWithRelations{})
	if d.Ingredients == nil || d.Utensils == nil || d.Steps == nil ||
		d.Categories == nil || d.Tags == nil || d.Images == nil {
		t.Fatalf("empty collections must marshal as [], not null: %+v", d)
	}
	if d.Cuisine != "" {
		t.Fatalf("nil cuisine must map to empty string, got %q", d.Cuisine)
	}
}

func TestToolRecipeVocabulary(t *testing.T) {
	_, out, err := toolRecipeVocabulary(context.Background(), nil, struct{}{})
	if err != nil {
		t.Fatalf("vocabulary: %v", err)
	}
	if len(out.Statuses) != 3 || len(out.Difficulties) != 3 || len(out.PriceLevels) != 3 {
		t.Fatalf("vocab sizes wrong: %+v", out)
	}
	if len(out.ReferenceKinds) != 3 || len(out.ImageRoles) != 3 {
		t.Fatalf("vocab kinds/roles wrong: %+v", out)
	}
	contains := func(s []string, v string) bool {
		for _, x := range s {
			if x == v {
				return true
			}
		}
		return false
	}
	if !contains(out.Statuses, recipes.StatusPublished) || !contains(out.Difficulties, recipes.DifficultyHard) {
		t.Fatalf("vocab values missing: %+v", out)
	}
}
