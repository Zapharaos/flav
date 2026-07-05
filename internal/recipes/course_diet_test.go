package recipes

import "testing"

func TestIsValidCourseAndDiet(t *testing.T) {
	for _, c := range []string{"", CourseStarter, CourseMain, CourseDessert, CourseSnack} {
		if !IsValidCourse(c) {
			t.Errorf("course %q should be valid", c)
		}
	}
	for _, c := range []string{"entree", "plat", "bogus"} {
		if IsValidCourse(c) {
			t.Errorf("course %q should be invalid", c)
		}
	}

	for _, d := range []string{DietVegan, DietVegetarian, DietMeat, DietGlutenFree} {
		if !IsValidDiet(d) {
			t.Errorf("diet %q should be valid", d)
		}
	}
	for _, d := range []string{"", "vegano", "carne"} {
		if IsValidDiet(d) {
			t.Errorf("diet %q should be invalid", d)
		}
	}
}

func TestRecipeInputCourseDietValidation(t *testing.T) {
	base := func() RecipeInput {
		in := RecipeInput{Title: "Soup"}
		in.Normalize()
		return in
	}

	// Empty course + no diets is valid (both optional).
	if ok, err := base().IsValid(); !ok || err != nil {
		t.Fatalf("empty course/diet should be valid: ok=%v err=%v", ok, err)
	}

	in := base()
	in.Course = "plat" // French label, not the internal enum value
	if ok, err := in.IsValid(); ok || err != ErrCourseInvalid {
		t.Errorf("bad course: ok=%v err=%v, want ErrCourseInvalid", ok, err)
	}

	in = base()
	in.Course = CourseMain
	in.Diets = []string{DietVegan, "nope"}
	if ok, err := in.IsValid(); ok || err != ErrDietInvalid {
		t.Errorf("bad diet: ok=%v err=%v, want ErrDietInvalid", ok, err)
	}

	in = base()
	in.Course = CourseDessert
	in.Diets = []string{DietVegan, DietGlutenFree}
	if ok, err := in.IsValid(); !ok || err != nil {
		t.Errorf("valid course/diet rejected: ok=%v err=%v", ok, err)
	}
}
