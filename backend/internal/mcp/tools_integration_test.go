package mcp

import (
	"context"
	"os"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/events"
	"github.com/Zapharaos/flav/backend/internal/auth/mcptokens"
	"github.com/Zapharaos/flav/backend/internal/auth/permissions"
	"github.com/Zapharaos/flav/backend/internal/auth/roles"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/Zapharaos/flav/backend/internal/wishes"
	"github.com/Zapharaos/flav/backend/migrations"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// setupMCP wires the global repositories to the Postgres pointed to by
// FLAV_TEST_DB_DSN and returns a context carrying an authenticated user, so the MCP
// tool handlers can be driven end-to-end. Skips when no DSN is configured.
func setupMCP(t *testing.T) (context.Context, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run MCP tool integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// No TRUNCATE: everything asserted here is user-scoped (fresh user per run) or
	// idempotent, so the test is safe against a shared DB and parallel packages.
	uid := uuid.New()
	db.MustExec(`INSERT INTO users (id, email, first_name, last_name, updated_at)
	             VALUES ($1, $2, 'T', 'U', now())`, uid, uid.String()+"@test.local")

	restores := []func(){
		permissions.ReplaceGlobals(permissions.NewPostgresRepository(db)),
		roles.ReplaceGlobals(roles.NewPostgresRepository(db)),
		users.ReplaceGlobals(users.NewPostgresRepository(db)),
		events.ReplaceGlobals(events.NewPostgresRepository(db)),
		mcptokens.ReplaceGlobals(mcptokens.NewPostgresRepository(db)),
		recipes.ReplaceGlobals(recipes.NewPostgresRepository(db)),
		family.ReplaceGlobals(family.NewPostgresRepository(db)),
		planning.ReplaceGlobals(planning.NewPostgresRepository(db)),
		wishes.ReplaceGlobals(wishes.NewPostgresRepository(db)),
		storage.ReplaceGlobals(storage.NewLocalStorage(t.TempDir())),
	}
	t.Cleanup(func() {
		for _, restore := range restores {
			restore()
		}
		_ = db.Close()
	})

	ctx := context.WithValue(context.Background(), app.ContextKeyUser,
		users.UserWithRoles{User: users.User{ID: uid}})
	return ctx, uid
}

func TestMCPRecipeToolFlow(t *testing.T) {
	ctx, _ := setupMCP(t)

	// create — by-name cuisine/tags/utensils/ingredients are resolved.
	_, created, err := toolRecipeCreate(ctx, nil, recipeCreateInput{
		Title:           "Pasta",
		Cuisine:         "Italian",
		Tags:            []string{"quick"},
		Ingredients:     []recipeIngredientInput{{Name: "pasta", Quantity: fptr(200), Unit: "g"}},
		Utensils:        []recipeUtensilInput{{Name: "pot"}},
		Steps:           []recipeStepInput{{Instruction: "Boil the pasta"}},
		PrepTimeMinutes: 5,
		CookTimeMinutes: 10,
		Status:          "published",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	r := created.Recipe
	if r.Title != "Pasta" || r.TotalTimeMinutes != 15 || r.Cuisine != "Italian" {
		t.Fatalf("create output wrong: %+v", r)
	}
	if len(r.Ingredients) != 1 || len(r.Steps) != 1 || len(r.Utensils) != 1 {
		t.Fatalf("relations: %+v", r)
	}
	id := r.ID

	// get
	_, got, err := toolRecipeGet(ctx, nil, recipeIDInput{ID: id})
	if err != nil || got.Recipe.ID != id {
		t.Fatalf("get: id=%s err=%v", got.Recipe.ID, err)
	}

	// patch — rename note, replace the tag set.
	note := "weeknight favourite"
	tags := []string{"dinner"}
	_, patched, err := toolRecipePatch(ctx, nil, recipePatchInput{ID: id, Note: &note, Tags: &tags})
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	if patched.Recipe.Note != note || len(patched.Recipe.Tags) != 1 || patched.Recipe.Tags[0] != "dinner" {
		t.Fatalf("patch output: note=%q tags=%v", patched.Recipe.Note, patched.Recipe.Tags)
	}

	// list filtered by status
	_, list, err := toolRecipeList(ctx, nil, recipeListInput{recipeFilterInput: recipeFilterInput{Statuses: []string{"published"}}})
	if err != nil || list.Total < 1 || len(list.Items) < 1 {
		t.Fatalf("list: total=%d err=%v", list.Total, err)
	}

	// shared ingredient library is idempotent via the MCP tool (unlike strict HTTP).
	_, i1, err := toolIngredientCreate(ctx, nil, nameCreateInput{Name: "pasta"})
	if err != nil {
		t.Fatalf("ingredient_create: %v", err)
	}
	_, i2, err := toolIngredientCreate(ctx, nil, nameCreateInput{Name: "  PASTA "})
	if err != nil {
		t.Fatalf("ingredient_create (2): %v", err)
	}
	if i1.Ingredient.ID != i2.Ingredient.ID {
		t.Fatalf("ingredient_create not idempotent: %s != %s", i1.Ingredient.ID, i2.Ingredient.ID)
	}

	// delete
	_, del, err := toolRecipeDelete(ctx, nil, recipeIDInput{ID: id})
	if err != nil || !del.Deleted {
		t.Fatalf("delete: %v", err)
	}
	if _, _, err := toolRecipeGet(ctx, nil, recipeIDInput{ID: id}); err == nil {
		t.Fatal("get after delete should error")
	}
}

func TestMCPUnauthenticated(t *testing.T) {
	// No DB needed: an empty context must be rejected before any repo access.
	if _, _, err := toolRecipeGet(context.Background(), nil, recipeIDInput{ID: uuid.New().String()}); err != errUnauthenticated {
		t.Fatalf("expected errUnauthenticated, got %v", err)
	}
	if _, _, err := toolIngredientList(context.Background(), nil, librarySearchInput{}); err != errUnauthenticated {
		t.Fatalf("expected errUnauthenticated, got %v", err)
	}
}
