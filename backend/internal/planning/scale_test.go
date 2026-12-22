package planning

import "testing"

func intPtr(n int) *int { return &n }

func TestScaleFactor(t *testing.T) {
	cases := []struct {
		name           string
		target         *int
		recipeServings int
		want           float64
	}{
		{"nil target uses recipe servings", nil, 4, 1},
		{"equal servings", intPtr(4), 4, 1},
		{"double", intPtr(8), 4, 2},
		{"half", intPtr(2), 4, 0.5},
		{"recipe servings zero guards div-by-zero", intPtr(4), 0, 1},
		{"recipe servings negative guards", intPtr(4), -2, 1},
		{"zero target ignored", intPtr(0), 4, 1},
		{"negative target ignored", intPtr(-3), 4, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ScaleFactor(c.target, c.recipeServings); got != c.want {
				t.Errorf("ScaleFactor(%v, %d) = %v, want %v", c.target, c.recipeServings, got, c.want)
			}
		})
	}
}
