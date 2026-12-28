package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestRepoDraftIsPrivate pins that a draft is reachable by its owner only, through every
// kind of grant, and that the same grants take effect once it is published.
func TestRepoDraftIsPrivate(t *testing.T) {
	grants := map[string]func(t *testing.T, repo *PostgresRepository, owner, viewer, recipeID uuid.UUID){
		// Created below with the default grant to every family of the owner.
		"family": func(*testing.T, *PostgresRepository, uuid.UUID, uuid.UUID, uuid.UUID) {},
		"recipe": func(t *testing.T, repo *PostgresRepository, owner, viewer, recipeID uuid.UUID) {
			if _, err := repo.ShareRecipe(owner, recipeID, viewer, SharePermEdit); err != nil {
				t.Fatalf("ShareRecipe: %v", err)
			}
		},
		"notebook": func(t *testing.T, repo *PostgresRepository, owner, viewer, _ uuid.UUID) {
			if _, err := repo.ShareNotebook(owner, viewer, SharePermEdit); err != nil {
				t.Fatalf("ShareNotebook: %v", err)
			}
		},
		"collection": func(*testing.T, *PostgresRepository, uuid.UUID, uuid.UUID, uuid.UUID) {},
	}
	for name, grant := range grants {
		t.Run(name, func(t *testing.T) {
			repo, owner := newTestRepo(t)
			viewer := insertUser(t, repo.conn)
			if name == "family" {
				makeFamilyWith(t, repo, owner, viewer)
			}

			in := sampleInput()
			in.Status = StatusDraft
			id, err := repo.Create(owner, in)
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			grant(t, repo, owner, viewer, id)

			// The collection is shared in every case, so its listing and count are checked too.
			colID, err := repo.CreateCollection(owner, CollectionInput{Name: "Drafts"})
			if err != nil {
				t.Fatalf("CreateCollection: %v", err)
			}
			if err := repo.AddRecipeToCollection(owner, colID, id); err != nil {
				t.Fatalf("AddRecipeToCollection: %v", err)
			}
			if _, err := repo.ShareCollection(owner, colID, viewer, SharePermEdit); err != nil {
				t.Fatalf("ShareCollection: %v", err)
			}

			assertReach := func(who string, user uuid.UUID, want int64) {
				t.Helper()
				if _, found, err := repo.RecipeOwner(user, id); err != nil || found != (want == 1) {
					t.Errorf("%s RecipeOwner: found=%v err=%v, want %d", who, found, err, want)
				}
				if _, _, found, err := repo.GetSharedRecipe(user, id); err != nil || found != (want == 1) {
					t.Errorf("%s GetSharedRecipe: found=%v err=%v, want %d", who, found, err, want)
				}
				if _, total, err := repo.ListAccessibleRecipes(user, ListFilter{}, nil); err != nil || total != want {
					t.Errorf("%s ListAccessibleRecipes: total=%d err=%v, want %d", who, total, err, want)
				}
				if _, total, err := repo.ListCollectionRecipes(user, colID, ListFilter{}); err != nil || total != want {
					t.Errorf("%s ListCollectionRecipes: total=%d err=%v, want %d", who, total, err, want)
				}
				if col, _, err := repo.GetCollection(user, colID); err != nil || int64(col.RecipeCount) != want {
					t.Errorf("%s collection count = %d err=%v, want %d", who, col.RecipeCount, err, want)
				}
				var ok bool
				if err := repo.conn.QueryRow(`SELECT `+RecipeAccessibleSQL("rc.id", "rc.user_id", "$1")+
					` FROM recipes rc WHERE rc.id = $2`, user, id).Scan(&ok); err != nil || ok != (want == 1) {
					t.Errorf("%s RecipeAccessibleSQL = %v err=%v, want %d", who, ok, err, want)
				}
			}
			setStatus := func(user uuid.UUID, status string) error {
				var patch RecipePatch
				patch.Status.Present, patch.Status.Value = true, status
				return repo.PatchShared(user, id, patch)
			}

			assertReach("owner", owner, 1)
			assertReach("viewer (draft)", viewer, 0)
			if err := setStatus(viewer, StatusPublished); err != ErrNotFound {
				t.Errorf("viewer patching a draft = %v, want ErrNotFound", err)
			}

			if err := setStatus(owner, StatusPublished); err != nil {
				t.Fatalf("publish: %v", err)
			}
			assertReach("viewer (published)", viewer, 1)
			if err := setStatus(viewer, StatusDraft); err != ErrShareForbidden {
				t.Errorf("viewer setting draft = %v, want ErrShareForbidden", err)
			}
		})
	}
}
