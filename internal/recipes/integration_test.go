package recipes

import (
	"os"
	"testing"

	"github.com/Zapharaos/flav-backend/migrations"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// fp returns a pointer to a float64 (for optional quantity/nutrition fields).
func fp(f float64) *float64 { return &f }

// newTestRepo connects to the Postgres pointed to by FLAV_TEST_DB_DSN, ensures the
// schema is migrated and returns a repository plus a fresh user id. Tests skip
// cleanly when the DSN is not set (e.g. plain CI).
//
// Each test gets its own user id and everything user-scoped is naturally isolated;
// the shared ingredient/utensil libraries are addressed with unique names where a
// count matters. We deliberately do NOT truncate, so the suite is safe to run
// against a shared database and in parallel with the MCP integration package.
func newTestRepo(t *testing.T) (*PostgresRepository, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run recipes DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return &PostgresRepository{conn: db}, insertUser(t, db)
}

func insertUser(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	db.MustExec(`INSERT INTO users (id, email, first_name, last_name, updated_at)
	             VALUES ($1, $2, 'T', 'U', now())`, id, id.String()+"@test.local")
	return id
}

func sampleInput() RecipeInput {
	in := RecipeInput{
		Title:           "Chocolate mousse",
		Cuisine:         "French",
		Categories:      []string{"dessert"},
		Tags:            []string{"veggie"},
		Servings:        4,
		PrepTimeMinutes: 20,
		RestTimeMinutes: 120,
		Ingredients: []IngredientInput{
			{Name: "dark chocolate", Quantity: fp(200), Unit: "g"},
			{Name: "egg", Quantity: fp(6)},
		},
		Utensils: []UtensilInput{{Name: "whisk"}, {Name: "bowl"}},
		Steps:    []StepInput{{Instruction: "Melt the chocolate"}, {Instruction: "Fold the whites"}},
		Status:   StatusPublished,
	}
	in.Normalize()
	return in
}

func TestRepoCreateAndGet(t *testing.T) {
	repo, uid := newTestRepo(t)

	id, err := repo.Create(uid, sampleInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	rec, found, err := repo.Get(uid, id)
	if err != nil || !found {
		t.Fatalf("Get: found=%v err=%v", found, err)
	}
	if rec.Title != "Chocolate mousse" {
		t.Errorf("title = %q", rec.Title)
	}
	if rec.TotalTimeMinutes != 140 {
		t.Errorf("total time = %d, want 140", rec.TotalTimeMinutes)
	}
	if rec.Cuisine == nil || rec.Cuisine.Name != "French" {
		t.Errorf("cuisine = %+v", rec.Cuisine)
	}
	if len(rec.Ingredients) != 2 || rec.Ingredients[0].Name == "" {
		t.Errorf("ingredients = %+v", rec.Ingredients)
	}
	if len(rec.Utensils) != 2 || len(rec.Steps) != 2 || len(rec.Categories) != 1 || len(rec.Tags) != 1 {
		t.Errorf("relations: utensils=%d steps=%d cats=%d tags=%d",
			len(rec.Utensils), len(rec.Steps), len(rec.Categories), len(rec.Tags))
	}
	// Get for a different user must not find it.
	other := insertUser(t, repo.conn)
	if _, found, _ := repo.Get(other, id); found {
		t.Error("recipe leaked across users")
	}
}

func TestRepoCourseAndDietFilter(t *testing.T) {
	repo, uid := newTestRepo(t)

	mk := func(title, course string, diets []string) uuid.UUID {
		in := RecipeInput{Title: title, Course: course, Diets: diets}
		in.Normalize()
		id, err := repo.Create(uid, in)
		if err != nil {
			t.Fatalf("Create %s: %v", title, err)
		}
		return id
	}

	aID := mk("Main veg", CourseMain, []string{DietVegan, DietGlutenFree})
	mk("Sweet", CourseDessert, []string{DietVegetarian})

	// Round-trip: course stored, diets loaded sorted.
	rec, _, _ := repo.Get(uid, aID)
	if rec.Course != CourseMain {
		t.Errorf("course = %q, want main", rec.Course)
	}
	if len(rec.Diets) != 2 || rec.Diets[0] != DietGlutenFree || rec.Diets[1] != DietVegan {
		t.Errorf("diets = %v, want [gluten_free vegan]", rec.Diets)
	}

	countTitles := func(f ListFilter) int {
		items, _, err := repo.List(uid, f)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		return len(items)
	}

	// Course filter keeps only the main.
	if n := countTitles(ListFilter{Courses: []string{CourseMain}}); n != 1 {
		t.Errorf("course=main → %d recipes, want 1", n)
	}
	// Single diet matches.
	if n := countTitles(ListFilter{Diets: []string{DietVegan}}); n != 1 {
		t.Errorf("diet=vegan → %d, want 1", n)
	}
	// Multiple diets are ANDed: vegan AND gluten_free → the main; vegan AND
	// dairy_free → none (the main lacks dairy_free).
	if n := countTitles(ListFilter{Diets: []string{DietVegan, DietGlutenFree}}); n != 1 {
		t.Errorf("diet=vegan+gluten_free → %d, want 1", n)
	}
	if n := countTitles(ListFilter{Diets: []string{DietVegan, DietDairyFree}}); n != 0 {
		t.Errorf("diet=vegan+dairy_free → %d, want 0", n)
	}

	// Patch replaces the diet set wholesale.
	var patch RecipePatch
	patch.Diets.Present, patch.Diets.Value = true, []string{DietVegan}
	if err := repo.Patch(uid, aID, patch); err != nil {
		t.Fatalf("Patch: %v", err)
	}
	if after, _, _ := repo.Get(uid, aID); len(after.Diets) != 1 || after.Diets[0] != DietVegan {
		t.Errorf("diets after patch = %v, want [vegan]", after.Diets)
	}
}

func TestRepoPatchStepsUpsert(t *testing.T) {
	repo, uid := newTestRepo(t)
	id, err := repo.Create(uid, sampleInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	before, _, _ := repo.Get(uid, id)
	if len(before.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(before.Steps))
	}
	keep := before.Steps[0].ID

	// Patch: keep step 0 (updated) and drop step 1; also flip a scalar field.
	var patch RecipePatch
	patch.Note.Present, patch.Note.Value = true, "family favourite"
	patch.Steps.Present = true
	patch.Steps.Value = []StepInput{{ID: &keep, Instruction: "Melt gently", DurationMinutes: 6}}
	if err := repo.Patch(uid, id, patch); err != nil {
		t.Fatalf("Patch: %v", err)
	}

	after, _, _ := repo.Get(uid, id)
	if len(after.Steps) != 1 {
		t.Fatalf("expected 1 step after upsert, got %d", len(after.Steps))
	}
	if after.Steps[0].ID != keep {
		t.Errorf("step id not preserved: %s != %s", after.Steps[0].ID, keep)
	}
	if after.Steps[0].Instruction != "Melt gently" || after.Steps[0].DurationMinutes != 6 {
		t.Errorf("step not updated: %+v", after.Steps[0])
	}
	if after.Note != "family favourite" {
		t.Errorf("note = %q", after.Note)
	}
}

func TestRepoSharedLibraryDedup(t *testing.T) {
	repo, uid := newTestRepo(t)
	other := insertUser(t, repo.conn)

	// Unique name so the count assertion is isolated from other tests/data.
	suffix := uuid.New().String()[:8]
	nameMixed := "Flourx-" + suffix // mixed case
	nameLower := "  flourx-" + suffix + " "

	a, err := repo.ResolveIngredient(uid, nameMixed)
	if err != nil {
		t.Fatalf("ResolveIngredient: %v", err)
	}
	// Different user, different casing/whitespace → same shared library entry.
	b, err := repo.ResolveIngredient(other, nameLower)
	if err != nil {
		t.Fatalf("ResolveIngredient (2): %v", err)
	}
	if a != b {
		t.Fatalf("shared ingredient not deduped: %s != %s", a, b)
	}

	// Explicit create of a duplicate name must fail with a unique violation.
	if _, err := repo.CreateIngredient(uid, nameMixed); err == nil {
		t.Fatal("duplicate CreateIngredient should error")
	}

	list, err := repo.ListIngredients(suffix, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListIngredients(%q): n=%d err=%v", suffix, len(list), err)
	}
}

func TestRepoSoftDelete(t *testing.T) {
	repo, uid := newTestRepo(t)
	id, _ := repo.Create(uid, sampleInput())

	if err := repo.Delete(uid, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, _ := repo.Get(uid, id); found {
		t.Error("soft-deleted recipe still visible")
	}
	if err := repo.Delete(uid, id); err != ErrNotFound {
		t.Errorf("second delete = %v, want ErrNotFound", err)
	}
}

func TestRepoRecipeImageGuard(t *testing.T) {
	repo, uid := newTestRepo(t)
	id, _ := repo.Create(uid, sampleInput())
	rec, _, _ := repo.Get(uid, id)
	stepID := rec.Steps[0].ID

	mk := func(recipeID uuid.UUID, owner uuid.UUID, role string, step *uuid.UUID) RecipeImage {
		return RecipeImage{
			ID: uuid.New(), RecipeID: recipeID, UserID: owner, Role: role, StepID: step,
			FileName: "x.jpg", StorageKey: "k/" + uuid.New().String(),
		}
	}

	// Valid recipe-level image.
	if err := repo.CreateRecipeImage(mk(id, uid, ImageCover, nil)); err != nil {
		t.Fatalf("cover image: %v", err)
	}
	// Valid step image (step belongs to the recipe).
	if err := repo.CreateRecipeImage(mk(id, uid, ImageStep, &stepID)); err != nil {
		t.Fatalf("step image: %v", err)
	}
	// Foreign owner → rejected (recipe not owned by that user).
	if err := repo.CreateRecipeImage(mk(id, insertUser(t, repo.conn), ImageCover, nil)); err != ErrNotFound {
		t.Errorf("foreign-owner image = %v, want ErrNotFound", err)
	}
	// step_id from another recipe → rejected.
	foreign := uuid.New()
	if err := repo.CreateRecipeImage(mk(id, uid, ImageStep, &foreign)); err != ErrNotFound {
		t.Errorf("foreign-step image = %v, want ErrNotFound", err)
	}

	imgs, err := repo.ListRecipeImages(uid, id)
	if err != nil || len(imgs) != 2 {
		t.Fatalf("ListRecipeImages: n=%d err=%v", len(imgs), err)
	}
}
