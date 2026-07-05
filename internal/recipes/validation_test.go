package recipes

import (
	"errors"
	"testing"
)

func TestRecipeInputNormalizeDefaults(t *testing.T) {
	var in RecipeInput
	in.Title = "Soup"
	in.Normalize()
	if in.Difficulty != DifficultyEasy || in.PriceLevel != PriceLow || in.Status != StatusDraft {
		t.Fatalf("Normalize defaults wrong: %+v", in)
	}
}

func TestRecipeInputIsValid(t *testing.T) {
	base := func() RecipeInput {
		in := RecipeInput{Title: "Soup"}
		in.Normalize()
		return in
	}

	cases := []struct {
		name    string
		mutate  func(*RecipeInput)
		wantErr error
	}{
		{"valid", func(*RecipeInput) {}, nil},
		{"empty title", func(in *RecipeInput) { in.Title = "" }, ErrTitleRequired},
		{"bad difficulty", func(in *RecipeInput) { in.Difficulty = "extreme" }, ErrDifficultyInvalid},
		{"bad price", func(in *RecipeInput) { in.PriceLevel = "free" }, ErrPriceInvalid},
		{"bad status", func(in *RecipeInput) { in.Status = "cooking" }, ErrStatusInvalid},
		{"bad nutri score", func(in *RecipeInput) { in.NutriScore = "Z" }, ErrScoreInvalid},
		{"bad green score", func(in *RecipeInput) { in.GreenScore = "F" }, ErrScoreInvalid},
		{"empty scores ok", func(in *RecipeInput) { in.NutriScore = ""; in.GreenScore = "" }, nil},
		{"negative prep", func(in *RecipeInput) { in.PrepTimeMinutes = -1 }, ErrTimeNegative},
		{"negative servings", func(in *RecipeInput) { in.Servings = -2 }, ErrTimeNegative},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			c.mutate(&in)
			ok, err := in.IsValid()
			if c.wantErr == nil {
				if !ok || err != nil {
					t.Fatalf("expected valid, got ok=%v err=%v", ok, err)
				}
				return
			}
			if ok || !errors.Is(err, c.wantErr) {
				t.Fatalf("expected %v, got ok=%v err=%v", c.wantErr, ok, err)
			}
		})
	}
}

func TestRecipePatchIsValid(t *testing.T) {
	// Empty patch is valid (nothing to change).
	if ok, err := (RecipePatch{}).IsValid(); !ok || err != nil {
		t.Fatalf("empty patch must be valid, got ok=%v err=%v", ok, err)
	}

	// Invalid present difficulty is rejected.
	p := RecipePatch{}
	p.Difficulty.Present, p.Difficulty.Value = true, "extreme"
	if ok, err := p.IsValid(); ok || !errors.Is(err, ErrDifficultyInvalid) {
		t.Fatalf("bad difficulty: ok=%v err=%v", ok, err)
	}

	// Valid present difficulty passes.
	p = RecipePatch{}
	p.Difficulty.Present, p.Difficulty.Value = true, DifficultyHard
	if ok, err := p.IsValid(); !ok || err != nil {
		t.Fatalf("valid difficulty: ok=%v err=%v", ok, err)
	}

	// Negative present time is rejected.
	p = RecipePatch{}
	p.PrepTimeMinutes.Present, p.PrepTimeMinutes.Value = true, -5
	if ok, err := p.IsValid(); ok || !errors.Is(err, ErrTimeNegative) {
		t.Fatalf("negative prep: ok=%v err=%v", ok, err)
	}
}

func TestEnumValidators(t *testing.T) {
	valid := map[string][]string{
		"difficulty": {DifficultyEasy, DifficultyMedium, DifficultyHard},
		"price":      {PriceLow, PriceMedium, PriceHigh},
		"status":     {StatusDraft, StatusPublished, StatusArchived},
		"score":      {"", "A", "B", "C", "D", "E"},
		"kind":       {KindCuisine, KindCategory, KindTag},
		"role":       {ImageCover, ImageGallery, ImageStep},
	}
	for _, v := range valid["difficulty"] {
		if !IsValidDifficulty(v) {
			t.Errorf("difficulty %q should be valid", v)
		}
	}
	for _, v := range valid["price"] {
		if !IsValidPriceLevel(v) {
			t.Errorf("price %q should be valid", v)
		}
	}
	for _, v := range valid["status"] {
		if !IsValidStatus(v) {
			t.Errorf("status %q should be valid", v)
		}
	}
	for _, v := range valid["score"] {
		if !IsValidScore(v) {
			t.Errorf("score %q should be valid", v)
		}
	}
	for _, v := range valid["kind"] {
		if !IsValidKind(v) {
			t.Errorf("kind %q should be valid", v)
		}
	}
	for _, v := range valid["role"] {
		if !IsValidImageRole(v) {
			t.Errorf("role %q should be valid", v)
		}
	}
	for _, bad := range []string{"x", "F", "brand", "thumbnail"} {
		if IsValidDifficulty(bad) || IsValidStatus(bad) || IsValidKind(bad) || IsValidImageRole(bad) {
			t.Errorf("%q must not validate as any enum", bad)
		}
	}
}

func TestValidationHelpers(t *testing.T) {
	if ok, err := (Reference{Kind: KindCuisine}).IsValid(); ok || !errors.Is(err, ErrReferenceNameRequired) {
		t.Fatalf("empty reference name: ok=%v err=%v", ok, err)
	}
	if ok, err := (Reference{Name: "X", Kind: "brand"}).IsValid(); ok || !errors.Is(err, ErrReferenceKindInvalid) {
		t.Fatalf("bad reference kind: ok=%v err=%v", ok, err)
	}
	if ok, _ := (Ingredient{}).IsValid(); ok {
		t.Fatal("empty ingredient name must be invalid")
	}
	if ok, _ := (Utensil{}).IsValid(); ok {
		t.Fatal("empty utensil name must be invalid")
	}
}
