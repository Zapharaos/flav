package planning

import (
	"testing"

	"github.com/google/uuid"
)

func TestMealPlanInputValidation(t *testing.T) {
	in := MealPlanInput{Name: "  Weeknight  ", Description: "  quick  "}
	in.Normalize()
	if in.Name != "Weeknight" || in.Description != "quick" {
		t.Fatalf("Normalize = %+v", in)
	}
	if ok, err := in.IsValid(); !ok || err != nil {
		t.Fatalf("valid input rejected: ok=%v err=%v", ok, err)
	}

	empty := MealPlanInput{Name: "   "}
	empty.Normalize()
	if ok, err := empty.IsValid(); ok || err != ErrMealPlanNameRequired {
		t.Fatalf("empty name: ok=%v err=%v", ok, err)
	}
}

func TestMealPlanEntryInputValidation(t *testing.T) {
	// Neither recipe nor label → invalid.
	empty := MealPlanEntryInput{Label: "  "}
	empty.Normalize()
	if ok, err := empty.IsValid(); ok || err != ErrMealPlanEntryEmpty {
		t.Fatalf("empty entry: ok=%v err=%v", ok, err)
	}
	// Free-text entry.
	txt := MealPlanEntryInput{Label: "  Leftovers  "}
	txt.Normalize()
	if txt.Label != "Leftovers" {
		t.Fatalf("Normalize label = %q", txt.Label)
	}
	if ok, _ := txt.IsValid(); !ok {
		t.Fatal("free-text entry rejected")
	}
	// Recipe-only entry (no label) is valid.
	rid := uuid.New()
	rec := MealPlanEntryInput{RecipeID: &rid}
	if ok, _ := rec.IsValid(); !ok {
		t.Fatal("recipe entry rejected")
	}
	// A positive servings override is valid; a non-positive one is rejected.
	good := MealPlanEntryInput{RecipeID: &rid, Servings: intPtr(4)}
	if ok, err := good.IsValid(); !ok || err != nil {
		t.Fatalf("positive servings rejected: ok=%v err=%v", ok, err)
	}
	bad := MealPlanEntryInput{RecipeID: &rid, Servings: intPtr(0)}
	if ok, err := bad.IsValid(); ok || err != ErrMealPlanEntryServingsInvalid {
		t.Fatalf("zero servings: ok=%v err=%v", ok, err)
	}
}

func TestShoppingListInputValidation(t *testing.T) {
	in := ShoppingListInput{Name: "  Groceries  "}
	in.Normalize()
	if in.Name != "Groceries" {
		t.Fatalf("Normalize = %q", in.Name)
	}
	if ok, _ := in.IsValid(); !ok {
		t.Fatal("valid list input rejected")
	}
	empty := ShoppingListInput{Name: ""}
	if ok, err := empty.IsValid(); ok || err != ErrShoppingListNameRequired {
		t.Fatalf("empty name: ok=%v err=%v", ok, err)
	}
}

func TestShoppingListItemInputValidation(t *testing.T) {
	in := ShoppingListItemInput{Name: "  Milk  ", Unit: "  L  "}
	in.Normalize()
	if in.Name != "Milk" || in.Unit != "L" {
		t.Fatalf("Normalize = %+v", in)
	}
	if ok, _ := in.IsValid(); !ok {
		t.Fatal("valid item rejected")
	}
	empty := ShoppingListItemInput{Name: "  "}
	empty.Normalize()
	if ok, err := empty.IsValid(); ok || err != ErrShoppingItemNameRequired {
		t.Fatalf("empty item name: ok=%v err=%v", ok, err)
	}
}

func TestCanEdit(t *testing.T) {
	if !canEdit(permOwner) || !canEdit("edit") {
		t.Fatal("owner/edit should be able to edit")
	}
	if canEdit("read") || canEdit("") {
		t.Fatal("read/empty should not be able to edit")
	}
}
