package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestRepoFavorites covers favoriting/unfavoriting a recipe, idempotency, the
// IsFavorite flag on Get/List, the favorites listing and the ownership guard.
func TestRepoFavorites(t *testing.T) {
	repo, owner := newTestRepo(t)

	rid, err := repo.Create(owner, sampleInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Not favorited yet: the flag is false on Get and List.
	if rec, found, _ := repo.Get(owner, rid); !found || rec.IsFavorite {
		t.Errorf("before favorite: found=%v IsFavorite=%v, want true/false", found, rec.IsFavorite)
	}

	// Favorite it (and prove idempotency).
	if err := repo.AddFavorite(owner, rid); err != nil {
		t.Fatalf("AddFavorite: %v", err)
	}
	if err := repo.AddFavorite(owner, rid); err != nil {
		t.Fatalf("AddFavorite (repeat): %v", err)
	}

	// The flag now shows on Get and List.
	if rec, found, _ := repo.Get(owner, rid); !found || !rec.IsFavorite {
		t.Errorf("after favorite Get: found=%v IsFavorite=%v, want true/true", found, rec.IsFavorite)
	}
	list, _, err := repo.List(owner, ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !favoriteFlag(list, rid) {
		t.Errorf("List did not mark recipe %s as favorite", rid)
	}

	// The favorites listing returns it, flagged.
	favs, total, err := repo.ListFavoriteRecipes(owner, ListFilter{})
	if err != nil || total != 1 || len(favs) != 1 || favs[0].ID != rid || !favs[0].IsFavorite {
		t.Fatalf("ListFavoriteRecipes: favs=%d total=%d err=%v", len(favs), total, err)
	}

	// Remove → gone from the listing and flag cleared (removing again is a no-op).
	if err := repo.RemoveFavorite(owner, rid); err != nil {
		t.Fatalf("RemoveFavorite: %v", err)
	}
	if err := repo.RemoveFavorite(owner, rid); err != nil {
		t.Fatalf("RemoveFavorite (repeat): %v", err)
	}
	if _, total, _ := repo.ListFavoriteRecipes(owner, ListFilter{}); total != 0 {
		t.Errorf("favorites total after remove = %d, want 0", total)
	}
	if rec, _, _ := repo.Get(owner, rid); rec.IsFavorite {
		t.Error("IsFavorite still set after remove")
	}

	// Guards: favoriting another user's / a missing recipe fails with ErrNotFound.
	stranger := insertUser(t, repo.conn)
	if err := repo.AddFavorite(stranger, rid); err != ErrNotFound {
		t.Errorf("cross-user favorite = %v, want ErrNotFound", err)
	}
	if err := repo.AddFavorite(owner, uuid.New()); err != ErrNotFound {
		t.Errorf("favorite missing recipe = %v, want ErrNotFound", err)
	}
}

// TestRepoFavoriteIsPersonal: a shared recipe carries the flag of its reader, not of its owner.
func TestRepoFavoriteIsPersonal(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)
	input := sampleInput()
	input.Status = StatusPublished
	rid, err := repo.Create(owner, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ShareRecipe(owner, rid, viewer, SharePermRead); err != nil {
		t.Fatal(err)
	}
	flag := func() bool {
		rec, _, found, err := repo.GetSharedRecipe(viewer, rid)
		if err != nil || !found {
			t.Fatalf("GetSharedRecipe: found=%v err=%v", found, err)
		}
		return rec.IsFavorite
	}

	if err := repo.AddFavorite(owner, rid); err != nil {
		t.Fatal(err)
	}
	if flag() {
		t.Error("the viewer sees the favorite of the owner")
	}
	if err := repo.RemoveFavorite(owner, rid); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddFavorite(viewer, rid); err != nil {
		t.Fatal(err)
	}
	if !flag() {
		t.Error("the viewer does not see their own favorite")
	}
}

// favoriteFlag reports whether the recipe with id in list is marked IsFavorite.
func favoriteFlag(list []RecipeWithRelations, id uuid.UUID) bool {
	for i := range list {
		if list[i].ID == id {
			return list[i].IsFavorite
		}
	}
	return false
}
