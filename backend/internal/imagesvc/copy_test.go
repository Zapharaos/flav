package imagesvc

import (
	"os"
	"strings"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/Zapharaos/flav/backend/migrations"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// TestCopyRecipeWithImages verifies that copying a shared recipe duplicates its
// image blobs to fresh keys and re-points step images at the copy's new steps.
// Skips unless FLAV_TEST_DB_DSN is set.
func TestCopyRecipeWithImages(t *testing.T) {
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run imagesvc DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	defer recipes.ReplaceGlobals(recipes.NewPostgresRepository(db))()
	defer storage.ReplaceGlobals(storage.NewLocalStorage(t.TempDir()))()

	owner := insertTestUser(t, db)
	viewer := insertTestUser(t, db)

	// A recipe with two steps.
	in := recipes.RecipeInput{
		Title:  "Cake",
		Status: recipes.StatusPublished,
		Steps:  []recipes.StepInput{{Instruction: "Mix"}, {Instruction: "Bake"}},
	}
	in.Normalize()
	recipeID, err := recipes.R().Create(owner, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	src, _, _ := recipes.R().Get(owner, recipeID)
	stepID := src.Steps[0].ID

	// A recipe-level cover image and a step image.
	if _, err := UploadRecipeImage(owner, recipeID, nil, recipes.ImageCover, "cover.jpg", "image/jpeg", strings.NewReader("\xff\xd8\xffcover-bytes")); err != nil {
		t.Fatalf("upload cover: %v", err)
	}
	if _, err := UploadRecipeImage(owner, recipeID, &stepID, recipes.ImageStep, "step.jpg", "image/jpeg", strings.NewReader("\xff\xd8\xffstep-bytes")); err != nil {
		t.Fatalf("upload step image: %v", err)
	}

	// Share read-only, then copy as the viewer.
	if _, err := recipes.R().ShareRecipe(owner, recipeID, viewer, recipes.SharePermRead); err != nil {
		t.Fatalf("ShareRecipe: %v", err)
	}
	newID, err := CopyRecipe(viewer, recipeID, false)
	if err != nil {
		t.Fatalf("CopyRecipe: %v", err)
	}

	cp, found, err := recipes.R().Get(viewer, newID)
	if err != nil || !found {
		t.Fatalf("Get copy: found=%v err=%v", found, err)
	}
	if len(cp.Images) != 2 {
		t.Fatalf("copy images = %d, want 2", len(cp.Images))
	}

	// Source keys, to assert the copy uses fresh (distinct) blobs.
	srcImgs, _ := recipes.R().ListRecipeImages(owner, recipeID)
	srcKeys := map[string]bool{}
	for _, s := range srcImgs {
		srcKeys[s.StorageKey] = true
	}

	newStepIDs := map[uuid.UUID]bool{}
	for _, s := range cp.Steps {
		newStepIDs[s.ID] = true
	}

	var sawStepImage bool
	for _, img := range cp.Images {
		if srcKeys[img.StorageKey] {
			t.Errorf("copy shares source blob key %q", img.StorageKey)
		}
		// The copied blob must exist and be readable.
		rc, err := storage.R().Open(img.StorageKey)
		if err != nil {
			t.Errorf("copied blob not readable (%q): %v", img.StorageKey, err)
			continue
		}
		rc.Close()
		if img.StepID != nil {
			sawStepImage = true
			if !newStepIDs[*img.StepID] {
				t.Errorf("step image points to %s, not one of the copy's steps", *img.StepID)
			}
		}
	}
	if !sawStepImage {
		t.Error("step image was not copied / re-pointed")
	}
}

func insertTestUser(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	db.MustExec(`INSERT INTO users (id, email, first_name, last_name, updated_at)
	             VALUES ($1, $2, 'T', 'U', now())`, id, id.String()+"@test.local")
	return id
}
