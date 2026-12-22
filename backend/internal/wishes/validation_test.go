package wishes

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestWishInputValidation(t *testing.T) {
	rid := uuid.New()
	cases := []struct {
		name    string
		in      WishInput
		wantErr error
	}{
		{"recipe only", WishInput{RecipeID: &rid}, nil},
		{"label only", WishInput{Label: "sushi"}, nil},
		{"both", WishInput{RecipeID: &rid, Label: "sushi"}, nil},
		{"neither", WishInput{}, ErrWishInvalid},
		{"whitespace label, no recipe", WishInput{Label: "   "}, ErrWishInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := c.in
			in.Normalize()
			_, err := in.IsValid()
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("IsValid() err = %v, want %v", err, c.wantErr)
			}
		})
	}
}

func TestWishInputNormalizeTrims(t *testing.T) {
	in := WishInput{Label: "  Curry  ", Note: "  soon  "}
	in.Normalize()
	if in.Label != "Curry" || in.Note != "soon" {
		t.Fatalf("Normalize() = %q / %q", in.Label, in.Note)
	}
}
