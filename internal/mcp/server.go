package mcp

import (
	"net/http"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// serverVersion is advertised to MCP clients during initialize.
const serverVersion = "1.0.0"

// NewHandler builds the MCP server, registers every recipes tool and returns a
// stateless Streamable-HTTP handler ready to be mounted in the router. Stateless
// mode means each HTTP request is self-contained, so the per-request user injected
// by Middleware is the one seen by the tool handlers.
func NewHandler() http.Handler {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "flav",
		Title:   "Flav — recipe manager",
		Version: serverVersion,
	}, nil)

	registerTools(server)

	return mcpsdk.NewStreamableHTTPHandler(
		func(*http.Request) *mcpsdk.Server { return server },
		&mcpsdk.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
		},
	)
}

// registerTools wires every tool onto the server. Descriptions are written for an
// LLM: they state what the tool does and the important conventions (minutes,
// per-serving nutrition, references by name, shared ingredient/utensil libraries).
func registerTools(s *mcpsdk.Server) {
	// Recipes
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_list",
		Description: "List and search the user's recipes with filters (status, difficulty, price level, nutri/green score, cuisine, category/tag/utensil names, max prep/total time, free-text query), sorting and pagination. Returns a page of recipes plus the total match count.",
	}, toolRecipeList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_get",
		Description: "Get a single recipe by id, including its ingredients, steps, utensils, categories, tags, images and total time.",
	}, toolRecipeGet)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_create",
		Description: "Create a recipe. Times are in minutes; nutritional values per serving. Cuisine/category/tag are per-user references and ingredients/utensils belong to a shared library — all passed by name and created automatically if new. title is required.",
	}, toolRecipeCreate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_patch",
		Description: "Partially update a recipe: only the provided fields change. Collections (ingredients, utensils, steps, categories, tags) replace the whole set when provided; an empty string clears the cuisine.",
	}, toolRecipePatch)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_delete",
		Description: "Delete (soft-delete) a recipe by id.",
	}, toolRecipeDelete)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_stats",
		Description: "Aggregate simple indicators (count, average prep/cook/total time, average calories) over the recipes matching the same filters as recipe_list. Pagination and sorting are ignored.",
	}, toolRecipeStats)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_vocabulary",
		Description: "Return the controlled vocabularies: valid statuses, difficulties, price levels, scores, reference kinds, image roles and sortable fields. Call this first if unsure which values are accepted.",
	}, toolRecipeVocabulary)

	// References (cuisine, category, tag) — per-user taxonomy
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_list",
		Description: "List the user's references of a given kind (cuisine, category or tag), with their ids, names and colors.",
	}, toolReferenceList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_create",
		Description: "Create a reference (cuisine/category/tag). Usually unnecessary since recipe tools create references by name, but useful to set a color up front.",
	}, toolReferenceCreate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_update",
		Description: "Rename a reference or change its color, by id.",
	}, toolReferenceUpdate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_delete",
		Description: "Delete a reference by id. Recipes keep their other data; the removed reference is simply unlinked.",
	}, toolReferenceDelete)

	// Shared libraries (ingredients, utensils)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "ingredient_list",
		Description: "List/search the shared ingredient library (all users see the same catalogue).",
	}, toolIngredientList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "ingredient_create",
		Description: "Add an ingredient to the shared library by name (idempotent: returns the existing one if it already exists). Editing/deleting is admin-only.",
	}, toolIngredientCreate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "utensil_list",
		Description: "List/search the shared utensil library.",
	}, toolUtensilList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "utensil_create",
		Description: "Add a utensil to the shared library by name (idempotent). Editing/deleting is admin-only.",
	}, toolUtensilCreate)

	// Recipe images
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_list",
		Description: "List the images (cover/gallery/step) attached to a recipe.",
	}, toolImageList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_read",
		Description: "Read an image's bytes, returned base64-encoded together with its file name and MIME type. Large files are rejected — download them via the HTTP API instead.",
	}, toolImageRead)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_upload",
		Description: "Attach an image to a recipe by uploading base64-encoded bytes. role defaults to 'gallery'; use role='step' with a stepId to attach it to a specific step.",
	}, toolImageUpload)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_delete",
		Description: "Delete a recipe image (metadata and stored file) by image id.",
	}, toolImageDelete)
}
