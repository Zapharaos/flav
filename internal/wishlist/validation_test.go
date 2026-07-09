package wishlist

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestWishListInputValidation(t *testing.T) {
	cases := []struct {
		name    string
		in      WishListInput
		wantErr error
	}{
		{"ok", WishListInput{Name: "Envies d'été"}, nil},
		{"trims to valid", WishListInput{Name: "  Envies  "}, nil},
		{"empty", WishListInput{Name: ""}, ErrWishListNameRequired},
		{"whitespace only", WishListInput{Name: "   "}, ErrWishListNameRequired},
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

func TestWishListInputNormalizeTrims(t *testing.T) {
	in := WishListInput{Name: "  Curry  ", Description: "  soon  "}
	in.Normalize()
	if in.Name != "Curry" || in.Description != "soon" {
		t.Fatalf("Normalize() = %q / %q", in.Name, in.Description)
	}
}

func TestWishListItemInputValidation(t *testing.T) {
	rid := uuid.New()
	cases := []struct {
		name    string
		in      WishListItemInput
		wantErr error
	}{
		{"recipe only", WishListItemInput{RecipeID: &rid}, nil},
		{"label only", WishListItemInput{Label: "sushi"}, nil},
		{"both", WishListItemInput{RecipeID: &rid, Label: "sushi"}, nil},
		{"neither", WishListItemInput{}, ErrWishItemInvalid},
		{"whitespace label, no recipe", WishListItemInput{Label: "   "}, ErrWishItemInvalid},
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

func TestCanEdit(t *testing.T) {
	if !canEdit(permOwner) {
		t.Error("owner should be able to edit")
	}
	if !canEdit(permFamily) {
		t.Error("family member should be able to edit")
	}
	if canEdit("read") {
		t.Error("read should not be able to edit")
	}
	if canEdit("") {
		t.Error("empty permission should not be able to edit")
	}
}
